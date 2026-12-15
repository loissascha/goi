//go:build sdl3

package sdl3

import (
	"fmt"
	"image"
	"image/draw"
	"runtime"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/loissascha/goi/internal/backend"
)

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

func Run(o backend.Config, library string, drawFrame func(*sdl.Renderer, float32, float32, float32) (bool, bool, error), closeFrame func(*sdl.Renderer)) error {
	if library == "" {
		library = sdl.Path()
	}
	if err := sdl.LoadLibrary(library); err != nil {
		return fmt.Errorf("load SDL 3.4 runtime %q: %w", library, err)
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
	driver := backend.Driver{Title: w.SetTitle, Minimize: w.Minimize, Maximize: w.Maximize, Fullscreen: w.SetFullscreen,
		Restore: func() error {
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
	defer closeFrame(r)
	if err = r.SetDrawBlendMode(sdl.BLENDMODE_BLEND); err != nil {
		return err
	}
	r.SetVSync(1) // Frame pacing below also handles backends without vsync.
	in := &o.Input
	o.Open(driver, func(text string) bool { return sdl.SetClipboardText(text) == nil })
	for {
		if o.Dispatch() {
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
				in.Blur()
			case sdl.EVENT_MOUSE_MOTION, sdl.EVENT_MOUSE_BUTTON_DOWN, sdl.EVENT_MOUSE_BUTTON_UP:
				if err = r.ConvertEventToRenderCoordinates(&e); err != nil {
					return err
				}
				if e.Type == sdl.EVENT_MOUSE_MOTION {
					m := e.MouseMotionEvent()
					in.Motion(m.X, m.Y)
				} else if m := e.MouseButtonEvent(); m.Button == uint8(sdl.BUTTON_LEFT) {
					in.Button(m.X, m.Y, m.Down)
				} else if m.Button == uint8(sdl.BUTTON_RIGHT) && m.Down {
					in.ContextClick(m.X, m.Y)
				}
			case sdl.EVENT_MOUSE_WHEEL:
				m := e.MouseWheelEvent()
				dy := m.Y
				if m.Direction == sdl.MOUSEWHEEL_FLIPPED {
					dy = -dy
				}
				in.Wheel(-dy * in.LineHeight)
			case sdl.EVENT_TEXT_INPUT:
				in.Text(e.TextInputEvent().Text)
			case sdl.EVENT_KEY_DOWN:
				k := e.KeyboardEvent()
				if k.Mod&(sdl.KMOD_CTRL|sdl.KMOD_GUI) != 0 {
					switch k.Key {
					case sdl.K_A:
						in.Key(backend.KeySelectAll, false)
					case sdl.K_C:
						in.Key(backend.KeyCopy, false)
					case sdl.K_X:
						in.Key(backend.KeyCut, false)
					case sdl.K_V:
						in.Paste(sdl.GetClipboardText)
					}
					continue
				}
				switch k.Key {
				case sdl.K_TAB:
					in.Tab(k.Mod&sdl.KMOD_SHIFT != 0, height)
				case sdl.K_ESCAPE:
					in.Escape()
				default:
					in.Key(sdlKeys[k.Key], k.Mod&sdl.KMOD_SHIFT != 0)
				}
			}
		}
		flags = w.Flags()
		o.State(flags&sdl.WINDOW_MAXIMIZED != 0, flags&sdl.WINDOW_FULLSCREEN != 0, flags&sdl.WINDOW_INPUT_FOCUS != 0)
		closed, edit, err := drawFrame(r, width, height, scale)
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

var sdlKeys = map[sdl.Keycode]backend.Key{
	sdl.K_UP: backend.KeyUp, sdl.K_DOWN: backend.KeyDown,
	sdl.K_RETURN: backend.KeyEnter, sdl.K_SPACE: backend.KeySpace, sdl.K_LEFT: backend.KeyLeft, sdl.K_RIGHT: backend.KeyRight,
	sdl.K_BACKSPACE: backend.KeyBackspace, sdl.K_DELETE: backend.KeyDelete, sdl.K_HOME: backend.KeyHome, sdl.K_END: backend.KeyEnd,
}
