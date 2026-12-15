//go:build !sdl3 && !goiwayland && !(darwin && goicocoa)

package goi

import (
	"fmt"
	"image"
	"math"
	"runtime"
	"time"

	"github.com/gogpu/gogpu"
	gc "github.com/gogpu/gpucontext"
	"github.com/gogpu/wgpu"
	"golang.org/x/image/draw"
)

const Backend = "native"

// Cocoa requires the process's original main thread.
func init() { runtime.LockOSThread() }

var nativeKeys = map[gc.Key]key{
	gc.KeyUp: keyUp, gc.KeyDown: keyDown,
	gc.KeyEnter: keyEnter, gc.KeySpace: keySpace, gc.KeyLeft: keyLeft, gc.KeyRight: keyRight,
	gc.KeyHome: keyHome, gc.KeyEnd: keyEnd, gc.KeyDelete: keyDelete, gc.KeyBackspace: keyBackspace,
}

type nativeInput interface {
	Size() (int, int)
	PollInputEvent() (gc.InputEvent, bool)
	ClipboardRead() (string, error)
}

func (s *windowState) events(app nativeInput, zoom float32) {
	_, h := app.Size()
	height := float32(h) / zoom
	for ev, ok := app.PollInputEvent(); ok; ev, ok = app.PollInputEvent() {
		switch e := ev.(type) {
		case gc.FocusEvent:
			if !e.Focused {
				s.focus = ""
				s.cancelDrag()
			}
		case gc.PointerEvent:
			x, y := float32(e.X)/zoom, float32(e.Y)/zoom
			switch e.Type {
			case gc.PointerDown, gc.PointerUp:
				if e.Button == gc.ButtonLeft {
					s.button(x, y, e.Type == gc.PointerDown)
				} else if e.Button == gc.ButtonRight && e.Type == gc.PointerDown {
					s.contextClick(x, y)
				}
			case gc.PointerMove:
				s.motion(x, y)
			case gc.PointerCancel:
				s.cancelDrag()
			}
		case gc.ScrollEvent:
			unit := 1 / zoom
			switch e.DeltaMode {
			case gc.ScrollDeltaLine:
				unit = s.theme.Height
			case gc.ScrollDeltaPage:
				unit = height
			}
			s.wheel(float32(e.DeltaY) * unit)
		case gc.KeyEvent:
			if !e.Pressed {
				continue
			}
			if e.Mods&(gc.ModControl|gc.ModSuper) != 0 {
				switch e.Key {
				case gc.KeyA:
					s.send(s.focus, action{key: keySelectAll})
				case gc.KeyC:
					s.send(s.focus, action{key: keyCopy})
				case gc.KeyX:
					s.send(s.focus, action{key: keyCut})
				case gc.KeyV:
					s.paste(app.ClipboardRead)
				}
				continue
			}
			switch e.Key {
			case gc.KeyTab:
				s.tab(e.Mods&gc.ModShift != 0, height)
			case gc.KeyEscape:
				s.escape()
			default:
				s.send(s.focus, action{key: nativeKeys[e.Key], shift: e.Mods&gc.ModShift != 0})
			}
		case gc.CharEvent:
			if e.Char >= 32 && e.Char != 127 {
				s.send(s.focus, action{text: string(e.Char)})
			}
		}
	}
}

func nativeIcon(icon image.Image) image.Image {
	if icon == nil || runtime.GOOS != "linux" {
		return nil
	}
	b := icon.Bounds()
	if b.Empty() || b.Dx() != b.Dy() || b.Dx() > 1024 {
		return nil
	}
	// GoGPU v0.56 sends _NET_WM_ICON in one X11 ChangeProperty request.
	// Its 16-bit word count cannot hold 256² pixels plus the header.
	if b.Dx() < 256 {
		return icon
	}
	dst := image.NewRGBA(image.Rect(0, 0, 128, 128))
	draw.CatmullRom.Scale(dst, dst.Bounds(), icon, b, draw.Src, nil)
	return dst
}

func run(o Options, s *windowState) error {
	config := gogpu.DefaultConfig().WithTitle(o.Title).WithSize(o.Width, o.Height).WithContinuousRender(true).WithResizable(!o.FixedSize)
	config = config.WithMinSize(o.MinWidth, o.MinHeight).WithMaxSize(o.MaxWidth, o.MaxHeight)
	if o.Fullscreen {
		config = config.WithFullscreen()
	}
	config = config.WithIcon(nativeIcon(o.Icon))
	switch o.Renderer {
	case "":
	case "vulkan":
		config = config.WithGraphicsAPI(gogpu.GraphicsAPIVulkan)
	case "metal":
		config = config.WithGraphicsAPI(gogpu.GraphicsAPIMetal)
	case "direct3d12", "dx12":
		config = config.WithGraphicsAPI(gogpu.GraphicsAPIDX12)
	case "gles":
		config = config.WithGraphicsAPI(gogpu.GraphicsAPIGLES)
	case "software":
		config = config.WithGraphicsAPI(gogpu.GraphicsAPISoftware)
	default:
		return fmt.Errorf("goi: unsupported native renderer %q", o.Renderer)
	}
	app := gogpu.NewApp(config)
	s.driver = windowDriver{
		title:    func(title string) error { app.SetTitle(title); return nil },
		minimize: func() error { app.Minimize(); return nil },
		maximize: func() error {
			if !app.IsMaximized() {
				app.Maximize()
			}
			return nil
		},
		restore: func() error {
			if app.IsFullscreen() {
				app.SetFullscreen(false)
			}
			if app.IsMaximized() {
				app.Maximize()
			} // GoGPU's Maximize toggles
			return nil
		},
		fullscreen: func(enabled bool) error { app.SetFullscreen(enabled); return nil },
	}
	s.copyText = func(text string) bool { return app.ClipboardWrite(text) == nil }
	r := &Renderer{}
	var frameErr error
	var lastFrame time.Time
	app.OnUpdate(func(float64) {
		if s.app != nil && s.app.dispatch() {
			app.Quit()
			return
		}
		if o.Maximized {
			s.driver.maximize()
			o.Maximized = false
		}
		// Software and some presentation modes do not block on vsync.
		time.Sleep(time.Second/60 - time.Since(lastFrame))
		lastFrame = time.Now()
		s.events(app, o.Scale)
	})
	app.OnDraw(func(ctx *gogpu.Context) {
		if frameErr != nil {
			return
		}
		w, h := ctx.FramebufferSize()
		if w <= 0 || h <= 0 {
			return
		}
		scale := float32(ctx.ScaleFactor()) * o.Scale
		if scale <= 0 {
			scale = o.Scale
		}
		if s.cache.size != max(1, int(math.Round(float64(s.theme.FontSize*scale)))) {
			r.atlas.reset()
		}
		r.ctx = ctx
		if r.device == nil {
			r.device = wgpu.DeviceFromHandle(app.GPUContextProvider().Device())
		}
		r.begin(w, h, scale)
		s.window.Maximized, s.window.Fullscreen, s.window.Focused = app.IsMaximized(), app.IsFullscreen(), app.HasFocus()
		closed, _, err := s.draw(r, float32(w)/scale, float32(h)/scale, scale)
		if err == nil {
			err = r.present()
		}
		frameErr = err
		if closed || err != nil {
			app.Quit()
		}
	})
	app.OnClose(func() {
		s.cache.close()
		if r.device != nil && o.OnClose != nil {
			o.OnClose(r)
		}
		r.close()
	})
	if err := app.Run(); err != nil {
		return err
	}
	return frameErr
}

// Vulkan exposes borrowed native handles when the selected API is Vulkan.
func Vulkan(r *Renderer) (VulkanContext, bool) {
	v := r.device.HAL().Vulkan
	return VulkanContext{v.Instance, v.PhysicalDevice, v.Device, v.QueueFamilyIndex, v.GetInstanceProcAddr}, v.Device != 0 && v.GetInstanceProcAddr != 0
}
