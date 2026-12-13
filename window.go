package goi

import (
	"fmt"
	"runtime"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
)

// Options configures one window. Zero values select defaults.
type Options struct {
	Title         string
	Width, Height int
	Theme         *Theme
	Scale         float32             // multiplier for the OS display scale
	Font          []byte              // optional TrueType/OpenType font
	Renderer      string              // force an SDL renderer, e.g. "vulkan" or "software"
	Library       string              // override the SDL3 shared library path
	OnClose       func(*sdl.Renderer) // release application resources before renderer destruction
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

// Run opens a resizable native window and calls frame until it closes.
// Call from main, with only one active Run at a time.
func Run(o Options, frame func(*UI)) error {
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
	if o.Width <= 0 {
		o.Width = 720
	}
	if o.Height <= 0 {
		o.Height = 520
	}
	if o.Title == "" {
		o.Title = "Goi"
	}
	if o.Scale <= 0 {
		o.Scale = 1
	}
	theme := Dark()
	if o.Theme != nil {
		theme = *o.Theme
	}
	if theme.Height <= 0 || theme.FontSize <= 0 || theme.Gap < 0 || theme.Padding < 0 {
		return fmt.Errorf("invalid theme dimensions")
	}
	w, err := sdl.CreateWindow(o.Title, o.Width, o.Height, sdl.WINDOW_RESIZABLE|sdl.WINDOW_HIGH_PIXEL_DENSITY)
	if err != nil {
		return err
	}
	defer w.Destroy()
	r, err := renderer(w, o.Renderer)
	if err != nil {
		return err
	}
	defer r.Destroy()
	if o.OnClose != nil {
		defer o.OnClose(r)
	}
	cache, err := newTextCache(o.Font)
	if err != nil {
		return err
	}
	defer cache.close()
	if err = r.SetDrawBlendMode(sdl.BLENDMODE_BLEND); err != nil {
		return err
	}
	r.SetVSync(1) // Frame pacing below also handles backends without vsync.
	i := input{}
	var scroll, limit float32
	for {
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
		i.actions = make(map[string][]action)
		var e sdl.Event
		for sdl.PollEvent(&e) {
			switch e.Type {
			case sdl.EVENT_QUIT, sdl.EVENT_WINDOW_CLOSE_REQUESTED:
				return nil
			case sdl.EVENT_WINDOW_FOCUS_LOST:
				i.capture = ""
				i.focus = ""
			case sdl.EVENT_MOUSE_MOTION, sdl.EVENT_MOUSE_BUTTON_DOWN, sdl.EVENT_MOUSE_BUTTON_UP:
				if err = r.ConvertEventToRenderCoordinates(&e); err != nil {
					return err
				}
				if e.Type == sdl.EVENT_MOUSE_MOTION {
					m := e.MouseMotionEvent()
					i.x, i.y = m.X, m.Y
					i.send(i.capture, action{drag: true, x: m.X})
				} else if m := e.MouseButtonEvent(); m.Button == uint8(sdl.BUTTON_LEFT) {
					i.button(m.X, m.Y, m.Down)
				}
			case sdl.EVENT_MOUSE_WHEEL:
				m := e.MouseWheelEvent()
				dy := m.Y
				if m.Direction == sdl.MOUSEWHEEL_FLIPPED {
					dy = -dy
				}
				scroll = min(limit, max(0, scroll-dy*theme.Height))
			case sdl.EVENT_TEXT_INPUT:
				i.send(i.focus, action{text: e.TextInputEvent().Text})
			case sdl.EVENT_KEY_DOWN:
				k := e.KeyboardEvent()
				switch k.Key {
				case sdl.K_TAB:
					i.tab(k.Mod&sdl.KMOD_SHIFT != 0)
					for _, t := range i.targets {
						if t.id != i.focus {
							continue
						}
						if t.box.Y < 0 {
							scroll += t.box.Y
						} else if bottom := t.box.Y + t.box.H; bottom > height {
							scroll += bottom - height
						}
						scroll = min(limit, max(0, scroll))
					}
				case sdl.K_ESCAPE:
					i.focus = ""
				default:
					i.send(i.focus, action{key: k.Key, mod: k.Mod})
				}
			}
		}
		if err = cache.resize(theme.FontSize * scale); err != nil {
			return err
		}
		u := UI{Theme: theme, Width: width, Height: height, r: r, input: &i, font: cache, scale: scale, x: theme.Padding, y: theme.Padding - scroll, w: max(0, width-2*theme.Padding), seen: make(map[string]bool)}
		c := theme.Background
		u.check(r.SetDrawColor(c.R, c.G, c.B, c.A))
		u.check(r.Clear())
		frame(&u)
		if u.err != nil {
			return u.err
		}
		if err = r.Present(); err != nil {
			return err
		}
		if u.closed {
			return nil
		}
		limit = max(0, u.y+scroll+theme.Padding-theme.Gap-height)
		scroll = min(scroll, limit)
		i.targets = u.targets
		if !u.seen[i.focus] {
			i.focus = ""
		}
		if !u.seen[i.capture] {
			i.capture = ""
		}
		edit := false
		for _, t := range i.targets {
			if t.id == i.focus {
				edit = t.edit
				break
			}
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
