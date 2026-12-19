//go:build !sdl3 && (gogpu || (!linux && !darwin && !windows) || android || ios)

package gogpu

import (
	"fmt"
	"image"
	"runtime"
	"time"

	gpu "github.com/gogpu/gogpu"
	gc "github.com/gogpu/gpucontext"
	"github.com/gogpu/wgpu"
	"github.com/loissascha/goi/internal/backend"
	"golang.org/x/image/draw"
)

// Cocoa requires the process's original main thread.
func init() { runtime.LockOSThread() }

var nativeKeys = map[gc.Key]backend.Key{
	gc.KeyUp: backend.KeyUp, gc.KeyDown: backend.KeyDown,
	gc.KeyEnter: backend.KeyEnter, gc.KeySpace: backend.KeySpace, gc.KeyLeft: backend.KeyLeft, gc.KeyRight: backend.KeyRight,
	gc.KeyHome: backend.KeyHome, gc.KeyEnd: backend.KeyEnd, gc.KeyDelete: backend.KeyDelete, gc.KeyBackspace: backend.KeyBackspace,
}

type nativeInput interface {
	Size() (int, int)
	PollInputEvent() (gc.InputEvent, bool)
	ClipboardRead() (string, error)
}

func Events(in *backend.Input, app nativeInput, zoom float32) {
	_, h := app.Size()
	height := float32(h) / zoom
	for ev, ok := app.PollInputEvent(); ok; ev, ok = app.PollInputEvent() {
		switch e := ev.(type) {
		case gc.FocusEvent:
			if !e.Focused {
				in.HeldLetters = [26]bool{}
				in.Blur()
			}
		case gc.PointerEvent:
			in.SetMods(backend.Modifiers(e.Modifiers))
			if in.Pen != nil {
				p := backend.PenState{}
				if e.PointerType == gc.PointerTypePen && e.Type != gc.PointerCancel && e.Type != gc.PointerLeave {
					p = backend.PenState{ID: uint64(e.PointerID), InRange: true, Eraser: e.Buttons.HasEraser(), HasPressure: true, Pressure: min(1, max(0, e.Pressure))}
					p.TiltX, p.TiltY, p.HasTilt = e.TiltX, e.TiltY, e.TiltX != 0 || e.TiltY != 0
				}
				in.Pen(p)
			}
			x, y := float32(e.X)/zoom, float32(e.Y)/zoom
			switch e.Type {
			case gc.PointerDown, gc.PointerUp:
				if e.Button == gc.ButtonLeft {
					in.Button(x, y, e.Type == gc.PointerDown)
				} else if e.Button == gc.ButtonRight || e.Button == gc.ButtonMiddle {
					in.Auxiliary(x, y, e.Button == gc.ButtonMiddle, e.Type == gc.PointerDown)
				}
			case gc.PointerMove:
				in.Motion(x, y)
			case gc.PointerCancel:
				in.CancelDrag()
			}
		case gc.ScrollEvent:
			unit := 1 / zoom
			switch e.DeltaMode {
			case gc.ScrollDeltaLine:
				unit = in.LineHeight
			case gc.ScrollDeltaPage:
				unit = height
			}
			in.Scroll(float32(e.DeltaX)*unit, float32(e.DeltaY)*unit)
		case gc.KeyEvent:
			in.SetMods(backend.Modifiers(e.Mods))
			var ch rune
			var repeat bool
			switch e.Key {
			case gc.KeyEscape:
				ch = backend.Escape
			case gc.KeyTab:
				ch = backend.Tab
			}
			if e.Key >= gc.KeyA && e.Key <= gc.KeyZ {
				index := e.Key - gc.KeyA
				ch = 'A' + rune(index)
				if e.Pressed {
					repeat = in.HeldLetters[index]
					in.Command('A'+rune(index), backend.Modifiers(e.Mods), repeat)
				}
				in.HeldLetters[index] = e.Pressed
			}
			in.Track(uint32(e.Key), ch, nativeKeys[e.Key], e.Pressed, false)
			if !e.Pressed {
				continue
			}
			if e.Mods&(gc.ModControl|gc.ModSuper) != 0 {
				if !backend.EditChord(backend.Modifiers(e.Mods), repeat) {
					continue
				}
				switch e.Key {
				case gc.KeyA:
					in.Key(backend.KeySelectAll, false)
				case gc.KeyC:
					in.Key(backend.KeyCopy, false)
				case gc.KeyX:
					in.Key(backend.KeyCut, false)
				case gc.KeyV:
					in.Paste(app.ClipboardRead)
				}
				continue
			}
			switch e.Key {
			case gc.KeyTab:
				in.Tab(e.Mods&gc.ModShift != 0, height)
			case gc.KeyEscape:
				in.Escape()
			default:
				in.Key(nativeKeys[e.Key], e.Mods&gc.ModShift != 0)
			}
		case gc.CharEvent:
			if e.Char >= 32 && e.Char != 127 {
				in.Text(string(e.Char))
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

func Run(o backend.Config, drawFrame func(*gpu.Context, *wgpu.Device, int, int, float32) (bool, error), closeFrame func()) error {
	config := gpu.DefaultConfig().WithTitle(o.Title).WithSize(o.Width, o.Height).WithContinuousRender(true).WithResizable(!o.FixedSize)
	config = config.WithMinSize(o.MinWidth, o.MinHeight).WithMaxSize(o.MaxWidth, o.MaxHeight)
	if o.Fullscreen {
		config = config.WithFullscreen()
	}
	config = config.WithIcon(nativeIcon(o.Icon))
	switch o.Renderer {
	case "":
	case "vulkan":
		config = config.WithGraphicsAPI(gpu.GraphicsAPIVulkan)
	case "metal":
		config = config.WithGraphicsAPI(gpu.GraphicsAPIMetal)
	case "direct3d12", "dx12":
		config = config.WithGraphicsAPI(gpu.GraphicsAPIDX12)
	case "gles":
		config = config.WithGraphicsAPI(gpu.GraphicsAPIGLES)
	case "software":
		config = config.WithGraphicsAPI(gpu.GraphicsAPISoftware)
	default:
		return fmt.Errorf("goi: unsupported native renderer %q", o.Renderer)
	}
	app := gpu.NewApp(config)
	driver := backend.Driver{
		Title:    func(title string) error { app.SetTitle(title); return nil },
		Minimize: func() error { app.Minimize(); return nil },
		Maximize: func() error {
			if !app.IsMaximized() {
				app.Maximize()
			}
			return nil
		},
		Restore: func() error {
			if app.IsFullscreen() {
				app.SetFullscreen(false)
			}
			if app.IsMaximized() {
				app.Maximize()
			} // GoGPU's Maximize toggles
			return nil
		},
		Fullscreen: func(enabled bool) error { app.SetFullscreen(enabled); return nil },
	}
	o.Open(driver, func(text string) bool { return app.ClipboardWrite(text) == nil })
	var device *wgpu.Device
	var frameErr error
	var lastFrame time.Time
	app.OnUpdate(func(float64) {
		if o.Dispatch() {
			app.Quit()
			return
		}
		if o.Maximized {
			driver.Maximize()
			o.Maximized = false
		}
		// Software and some presentation modes do not block on vsync.
		time.Sleep(time.Second/60 - time.Since(lastFrame))
		lastFrame = time.Now()
		Events(&o.Input, app, o.Scale)
	})
	app.OnDraw(func(ctx *gpu.Context) {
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
		if device == nil {
			device = wgpu.DeviceFromHandle(app.GPUContextProvider().Device())
		}
		o.State(app.IsMaximized(), app.IsFullscreen(), app.HasFocus())
		closed, err := drawFrame(ctx, device, w, h, scale)
		frameErr = err
		if closed || err != nil {
			app.Quit()
		}
	})
	app.OnClose(closeFrame)
	if err := app.Run(); err != nil {
		return err
	}
	return frameErr
}
