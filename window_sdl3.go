//go:build sdl3

package goi

import (
	"fmt"
	"image"
	"image/draw"
	"runtime"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
)

const Backend = "sdl3"

type Renderer = sdl.Renderer
type Texture = sdl.Texture
type Vertex = sdl.Vertex
type Point = sdl.FPoint
type FloatColor = sdl.FColor
type Rect = sdl.FRect
type clipRect = sdl.Rect

func newGlyphTexture(r *Renderer, w, h int, pixels []byte) (*Texture, error) {
	t, err := r.CreateTexture(sdl.PIXELFORMAT_RGBA32, sdl.TEXTUREACCESS_STATIC, w, h)
	if err != nil {
		return nil, err
	}
	if err = t.Update(nil, pixels, int32(4*w)); err == nil {
		err = t.SetBlendMode(sdl.BLENDMODE_BLEND)
	}
	if err != nil {
		t.Destroy()
		return nil, err
	}
	return t, nil
}

func Vulkan(r *Renderer) (ctx VulkanContext, ok bool) {
	props := r.Properties()
	ctx.Device = uintptr(props.PointerProperty("SDL.renderer.vulkan.device"))
	if ctx.Device == 0 {
		return ctx, false
	}
	ctx.Instance = uintptr(props.PointerProperty("SDL.renderer.vulkan.instance"))
	ctx.PhysicalDevice = uintptr(props.PointerProperty("SDL.renderer.vulkan.physical_device"))
	family := props.NumberProperty("SDL.renderer.vulkan.graphics_queue_family_index", -1)
	proc, err := sdl.Vulkan_GetVkGetInstanceProcAddr()
	ctx.GraphicsFamily = uint32(family)
	ctx.GetInstanceProcAddr = uintptr(proc)
	return ctx, err == nil && family >= 0 && ctx.Instance != 0 && ctx.PhysicalDevice != 0
}

func renderer(w *sdl.Window, requested string) (*sdl.Renderer, error) {
	if requested != "" {
		return w.CreateRenderer(requested)
	}
	names := []string{"vulkan"}
	switch runtime.GOOS {
	case "darwin":
		names = append(names, "metal")
	case "windows":
		names = append(names, "direct3d12", "direct3d11")
	}
	names = append(names, "opengl", "opengles2", "software")
	var last error
	for _, name := range names {
		r, err := w.CreateRenderer(name)
		if err == nil {
			return r, nil
		}
		last = err
	}
	return nil, fmt.Errorf("no SDL renderer available (tried %v): %w", names, last)
}

func setWindowIcon(w *sdl.Window, icon image.Image) {
	b := icon.Bounds()
	if b.Empty() || b.Dx() != b.Dy() || b.Dx() > 1024 {
		return
	}
	surface, err := sdl.CreateSurface(b.Dx(), b.Dy(), sdl.PIXELFORMAT_RGBA32)
	if err != nil {
		return
	}
	defer surface.Destroy()
	// SDL expects straight alpha. Write directly into its pitched pixel storage.
	dst := &image.NRGBA{Pix: surface.Pixels(), Stride: int(surface.Pitch), Rect: b}
	draw.Draw(dst, b, icon, b.Min, draw.Src)
	// A missing compositor icon protocol must not prevent startup.
	_ = w.SetIcon(surface)
}

func run(o Options, state *windowState) error {
	if o.Library == "" {
		o.Library = sdl.Path()
	}
	if err := sdl.LoadLibrary(o.Library); err != nil {
		return fmt.Errorf("load SDL 3.4 runtime %q: %w", o.Library, err)
	}
	defer sdl.CloseLibrary()
	if err := sdl.Init(sdl.INIT_VIDEO); err != nil {
		return err
	}
	defer sdl.Quit()
	flags := sdl.WINDOW_HIGH_PIXEL_DENSITY
	if !o.FixedSize {
		flags |= sdl.WINDOW_RESIZABLE
	}
	if o.Maximized {
		flags |= sdl.WINDOW_MAXIMIZED
	}
	if o.Fullscreen {
		flags |= sdl.WINDOW_FULLSCREEN
	}
	w, err := sdl.CreateWindow(o.Title, o.Width, o.Height, flags)
	if err != nil {
		return err
	}
	defer w.Destroy()
	if o.MinWidth != 0 || o.MinHeight != 0 {
		if err := w.SetMinimumSize(int32(o.MinWidth), int32(o.MinHeight)); err != nil {
			return err
		}
	}
	if o.MaxWidth != 0 || o.MaxHeight != 0 {
		if err := w.SetMaximumSize(int32(o.MaxWidth), int32(o.MaxHeight)); err != nil {
			return err
		}
	}
	state.driver = windowDriver{title: w.SetTitle, minimize: w.Minimize, maximize: w.Maximize, fullscreen: w.SetFullscreen,
		restore: func() error {
			if w.Flags()&sdl.WINDOW_FULLSCREEN != 0 {
				if err := w.SetFullscreen(false); err != nil {
					return err
				}
			}
			return w.Restore()
		},
	}
	if o.Icon != nil {
		setWindowIcon(w, o.Icon)
	}
	r, err := renderer(w, o.Renderer)
	if err != nil {
		return err
	}
	defer r.Destroy()
	if o.OnClose != nil {
		defer o.OnClose(r)
	}
	defer state.cache.close()
	if err = r.SetDrawBlendMode(sdl.BLENDMODE_BLEND); err != nil {
		return err
	}
	r.SetVSync(1) // Frame pacing below also handles backends without vsync.
	i := &state.input
	i.copyText = func(text string) bool { return sdl.SetClipboardText(text) == nil }
	for {
		if state.app != nil && state.app.dispatch() {
			return nil
		}
		start := time.Now()
		ds, err := w.DisplayScale()
		if err != nil {
			return err
		}
		scale := ds * o.Scale
		if scale <= 0 {
			scale = o.Scale
		}
		if err = r.SetScale(scale, scale); err != nil {
			return err
		}
		pw, ph, err := r.RenderOutputSize()
		if err != nil {
			return err
		}
		width, height := float32(pw)/scale, float32(ph)/scale
		var e sdl.Event
		for sdl.PollEvent(&e) {
			switch e.Type {
			case sdl.EVENT_QUIT, sdl.EVENT_WINDOW_CLOSE_REQUESTED:
				return nil
			case sdl.EVENT_WINDOW_FOCUS_LOST:
				i.cancelDrag()
				i.focus = ""
			case sdl.EVENT_MOUSE_MOTION, sdl.EVENT_MOUSE_BUTTON_DOWN, sdl.EVENT_MOUSE_BUTTON_UP:
				if err = r.ConvertEventToRenderCoordinates(&e); err != nil {
					return err
				}
				if e.Type == sdl.EVENT_MOUSE_MOTION {
					m := e.MouseMotionEvent()
					i.motion(m.X, m.Y)
				} else if m := e.MouseButtonEvent(); m.Button == uint8(sdl.BUTTON_LEFT) {
					i.button(m.X, m.Y, m.Down)
				} else if m.Button == uint8(sdl.BUTTON_RIGHT) && m.Down {
					i.contextClick(m.X, m.Y)
				}
			case sdl.EVENT_MOUSE_WHEEL:
				m := e.MouseWheelEvent()
				dy := m.Y
				if m.Direction == sdl.MOUSEWHEEL_FLIPPED {
					dy = -dy
				}
				state.wheel(-dy * state.theme.Height)
			case sdl.EVENT_TEXT_INPUT:
				i.send(i.focus, action{text: e.TextInputEvent().Text})
			case sdl.EVENT_KEY_DOWN:
				k := e.KeyboardEvent()
				if k.Mod&(sdl.KMOD_CTRL|sdl.KMOD_GUI) != 0 {
					switch k.Key {
					case sdl.K_A:
						i.send(i.focus, action{key: keySelectAll})
					case sdl.K_C:
						i.send(i.focus, action{key: keyCopy})
					case sdl.K_X:
						i.send(i.focus, action{key: keyCut})
					case sdl.K_V:
						state.paste(sdl.GetClipboardText)
					}
					continue
				}
				switch k.Key {
				case sdl.K_TAB:
					state.tab(k.Mod&sdl.KMOD_SHIFT != 0, height)
				case sdl.K_ESCAPE:
					i.escape()
				default:
					i.send(i.focus, action{key: sdlKeys[k.Key], shift: k.Mod&sdl.KMOD_SHIFT != 0})
				}
			}
		}
		flags = w.Flags()
		state.window.Maximized = flags&sdl.WINDOW_MAXIMIZED != 0
		state.window.Fullscreen = flags&sdl.WINDOW_FULLSCREEN != 0
		state.window.Focused = flags&sdl.WINDOW_INPUT_FOCUS != 0
		closed, edit, err := state.draw(r, width, height, scale)
		if err != nil {
			return err
		}
		if err = r.Present(); err != nil {
			return err
		}
		if closed {
			return nil
		}
		if edit != w.TextInputActive() {
			if edit {
				err = w.StartTextInput()
			} else {
				err = w.StopTextInput()
			}
			if err != nil {
				return err
			}
		}
		time.Sleep(time.Second/60 - time.Since(start))
	}
}

var sdlKeys = map[sdl.Keycode]key{
	sdl.K_UP: keyUp, sdl.K_DOWN: keyDown,
	sdl.K_RETURN: keyEnter, sdl.K_SPACE: keySpace, sdl.K_LEFT: keyLeft, sdl.K_RIGHT: keyRight,
	sdl.K_BACKSPACE: keyBackspace, sdl.K_DELETE: keyDelete, sdl.K_HOME: keyHome, sdl.K_END: keyEnd,
}
