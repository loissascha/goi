//go:build sdl3

package sdl3

import (
	"fmt"
	"image"
	"image/draw"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/loissascha/goi/internal/backend"
)

func renderer(w *sdl.Window, requested string) (*sdl.Renderer, error) {
	if requested != "" && requested != "auto" {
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

func Run(o backend.Config, library string, setWake func(func()), drawFrame func(*sdl.Renderer, float32, float32, float32) (bool, bool, error), closeFrame func(*sdl.Renderer)) error {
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
	shapes := [...]sdl.SystemCursor{0, 11, 1, 7, 3, 8, 5, 6, 11, 9, 9, 10, 2}
	cursors := map[uint8]*sdl.Cursor{}
	cursors[0], _ = sdl.GetDefaultCursor()
	defer func() {
		_ = sdl.SetCursor(cursors[0])
		for i, c := range cursors {
			if i != 0 && c != nil {
				c.Destroy()
			}
		}
	}()
	var current uint8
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
	// Replay modifiers in event order. GetModState during polling may
	// already reflect a key release queued after a click.
	in.SetMods(modifiers(sdl.GetModState()))
	var pen backend.PenState
	var lastCaret sdl.Rect
	var composing bool
	o.Open(driver, func(text string) bool { return sdl.SetClipboardText(text) == nil })
	// SDL presents directly, so we cannot compare command buffers. After
	// startup or an event, allow two follow-up frames for late UI changes.
	remaining := 3
	var wake func()
	var queued atomic.Bool
	if setWake != nil {
		wake = func() {
			// A burst of worker results needs only one event in the SDL queue.
			if !queued.Swap(true) {
				if err := sdl.PushEvent(&sdl.Event{Type: sdl.EVENT_USER}); err != nil {
					queued.Store(false)
				}
			}
		}
		setWake(wake)
		defer setWake(nil)
	}
	clipboard, detach := attach(library, wake)
	defer detach()
	for {
		var e sdl.Event
		waited := setWake != nil && remaining == 0
		if waited {
			// WaitEvent consumes the first event. Deliver it before polling.
			if err := sdl.WaitEvent(&e); err != nil {
				return err
			}
		}
		clipboard.service()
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
		for waited || sdl.PollEvent(&e) {
			waited = false
			remaining = 3
			switch e.Type {
			case sdl.EVENT_USER:
				queued.Store(false)
			case sdl.EVENT_QUIT, sdl.EVENT_WINDOW_CLOSE_REQUESTED:
				if o.AllowClose == nil || o.AllowClose() {
					return nil
				}
			case sdl.EVENT_WINDOW_FOCUS_LOST:
				pen = backend.PenState{}
				in.Blur()
			case sdl.EVENT_PEN_PROXIMITY_IN, sdl.EVENT_PEN_PROXIMITY_OUT, sdl.EVENT_PEN_AXIS, sdl.EVENT_PEN_DOWN, sdl.EVENT_PEN_UP, sdl.EVENT_PEN_BUTTON_DOWN, sdl.EVENT_PEN_BUTTON_UP, sdl.EVENT_PEN_MOTION:
				if err := deliverPen(in, r, &pen, &e); err != nil {
					return err
				}
			case sdl.EVENT_MOUSE_MOTION, sdl.EVENT_MOUSE_BUTTON_DOWN, sdl.EVENT_MOUSE_BUTTON_UP:
				const penMouseID = sdl.MouseID(0xfffffffe)
				if e.Type == sdl.EVENT_MOUSE_MOTION && e.MouseMotionEvent().Which == penMouseID || e.Type != sdl.EVENT_MOUSE_MOTION && e.MouseButtonEvent().Which == penMouseID {
					continue
				}
				if pen.InRange {
					pen = backend.PenState{}
					in.Pen(pen)
				}
				if err = r.ConvertEventToRenderCoordinates(&e); err != nil {
					return err
				}
				if e.Type == sdl.EVENT_MOUSE_MOTION {
					m := e.MouseMotionEvent()
					in.Motion(m.X, m.Y)
				} else if m := e.MouseButtonEvent(); m.Button == uint8(sdl.BUTTON_LEFT) {
					in.Button(m.X, m.Y, m.Down)
				} else if m.Button == uint8(sdl.BUTTON_RIGHT) || m.Button == uint8(sdl.BUTTON_MIDDLE) {
					in.Auxiliary(m.X, m.Y, m.Button == uint8(sdl.BUTTON_MIDDLE), m.Down)
				} else if m.Down && in.Navigate != nil && (m.Button == uint8(sdl.BUTTON_X1) || m.Button == uint8(sdl.BUTTON_X2)) {
					in.Navigate(m.Button == uint8(sdl.BUTTON_X2))
				}
			case sdl.EVENT_MOUSE_WHEEL:
				m := e.MouseWheelEvent()
				x, y, err := r.RenderCoordinatesFromWindow(m.MouseX, m.MouseY)
				if err != nil {
					return err
				}
				in.SetPosition(x, y)
				dx, dy := m.X, m.Y
				if m.Direction == sdl.MOUSEWHEEL_FLIPPED {
					dy = -dy
					dx = -dx
				}
				// SDL can report fractional steps from high-resolution devices.
				if dx == float32(int(dx)) && dy == float32(int(dy)) {
					in.ScrollSteps(dx*in.LineHeight, -dy*in.LineHeight)
				} else {
					in.Scroll(dx*in.LineHeight, -dy*in.LineHeight)
				}
			case sdl.EVENT_TEXT_EDITING:
				if in.Preedit != nil {
					e := e.TextEditingEvent()
					in.Preedit(e.Text, int(e.Start), int(e.Length))
					composing = e.Text != ""
				}
			case sdl.EVENT_TEXT_INPUT:
				composing = false
				in.Text(e.TextInputEvent().Text)
			case sdl.EVENT_KEY_UP:
				in.SetMods(modifiers(e.KeyboardEvent().Mod))
				in.Track(uint32(e.KeyboardEvent().Scancode), 0, 0, false, false)
			case sdl.EVENT_KEY_DOWN:
				k := e.KeyboardEvent()
				if in.Composing != nil && in.Composing() {
					if k.Key == sdl.K_ESCAPE {
						_ = w.ClearComposition()
						in.Preedit("", 0, 0)
						composing = false
					}
					continue
				}
				in.Command(rune(k.Key), modifiers(k.Mod), k.Repeat)
				ch := rune(k.Key)
				switch k.Key {
				case sdl.K_ESCAPE:
					ch = backend.Escape
				case sdl.K_TAB:
					ch = backend.Tab
				}
				in.Track(uint32(k.Scancode), ch, sdlKeys[k.Key], true, k.Repeat)
				if in.NavigateKey(sdlKeys[k.Key], modifiers(k.Mod), k.Repeat) || in.EditMotion(sdlKeys[k.Key], modifiers(k.Mod)) {
					continue
				}
				if k.Mod&(sdl.KMOD_CTRL|sdl.KMOD_GUI) != 0 {
					if !backend.EditChord(modifiers(k.Mod), k.Repeat) {
						continue
					}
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
		if next := o.Cursor(); next != current {
			current = next
			if _, ok := cursors[next]; !ok {
				cursors[next], _ = sdl.CreateSystemCursor(shapes[next])
			}
			c := cursors[next]
			if c == nil {
				c = cursors[0]
			}
			_ = sdl.SetCursor(c)
		}
		if err != nil {
			return err
		}
		if err = r.Present(); err != nil {
			return err
		}
		if closed {
			return nil
		}
		if setWake != nil {
			remaining--
		}
		if composing && in.Composing != nil && !in.Composing() {
			_ = w.ClearComposition()
			composing = false
		}
		if edit && in.TextCaret != nil {
			x, y, cw, ch := in.TextCaret()
			if ch > 0 {
				left, top, e1 := r.RenderCoordinatesToWindow(x, y)
				right, bottom, e2 := r.RenderCoordinatesToWindow(x+cw, y+ch)
				rect := sdl.Rect{X: int32(left), Y: int32(top), W: max(1, int32(right-left)), H: max(1, int32(bottom-top))}
				if e1 == nil && e2 == nil && rect != lastCaret {
					if w.SetTextInputArea(&rect, 0) == nil {
						lastCaret = rect
					}
				}
			}
		} else {
			lastCaret = sdl.Rect{}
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

func modifiers(m sdl.Keymod) backend.Modifiers {
	return backend.Mods(m&sdl.KMOD_SHIFT != 0, m&sdl.KMOD_CTRL != 0, m&sdl.KMOD_ALT != 0, m&sdl.KMOD_GUI != 0)
}

func deliverPen(in *backend.Input, r *sdl.Renderer, p *backend.PenState, e *sdl.Event) error {
	id := uint64(e.PenProximityEvent().Which) // shared SDL pen event prefix
	if e.Type == sdl.EVENT_PEN_PROXIMITY_OUT {
		if p.ID == id {
			*p = backend.PenState{}
			in.CancelDrag()
			in.Pen(*p)
		}
		return nil
	}
	if p.ID != id {
		*p = backend.PenState{ID: id}
	}
	p.InRange = true
	switch e.Type {
	case sdl.EVENT_PEN_AXIS:
		a := e.PenAxisEvent()
		switch a.Axis {
		case sdl.PEN_AXIS_XTILT:
			p.TiltX, p.HasTilt = a.Value, true
		case sdl.PEN_AXIS_YTILT:
			p.TiltY, p.HasTilt = a.Value, true
		}
		if a.Axis == sdl.PEN_AXIS_PRESSURE {
			p.Pressure, p.HasPressure = min(1, max(0, a.Value)), true
		}
	case sdl.EVENT_PEN_BUTTON_DOWN, sdl.EVENT_PEN_BUTTON_UP:
		b := e.PenButtonEvent()
		mask := uint32(1) << (b.Button - 1)
		if b.Down {
			p.Buttons |= mask
		} else {
			p.Buttons &^= mask
		}
	case sdl.EVENT_PEN_DOWN, sdl.EVENT_PEN_UP:
		t := e.PenTouchEvent()
		p.Eraser = t.Eraser
		if !t.Down {
			p.Pressure, p.HasPressure = 0, false
		}
		in.Pen(*p)
		x, y, err := r.RenderCoordinatesFromWindow(t.X, t.Y)
		if err != nil {
			return err
		}
		in.Button(x, y, t.Down)
		return nil
	case sdl.EVENT_PEN_MOTION:
		m := e.PenMotionEvent()
		x, y, err := r.RenderCoordinatesFromWindow(m.X, m.Y)
		if err != nil {
			return err
		}
		in.Pen(*p)
		in.Motion(x, y)
		return nil
	}
	in.Pen(*p)
	return nil
}

var sdlKeys = map[sdl.Keycode]backend.Key{
	sdl.K_UP: backend.KeyUp, sdl.K_DOWN: backend.KeyDown,
	sdl.K_RETURN: backend.KeyEnter, sdl.K_SPACE: backend.KeySpace, sdl.K_LEFT: backend.KeyLeft, sdl.K_RIGHT: backend.KeyRight,
	sdl.K_BACKSPACE: backend.KeyBackspace, sdl.K_DELETE: backend.KeyDelete, sdl.K_HOME: backend.KeyHome, sdl.K_END: backend.KeyEnd,
}
