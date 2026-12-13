package goi

import (
	"fmt"
	"image"
)

// Options configures one window. Zero values select defaults.
type Options struct {
	Title         string
	AppID         string      // Wayland desktop entry ID (goiwayland only)
	Icon          image.Image // optional square runtime icon (1–1024 px), where supported
	Width, Height int
	Theme         *Theme
	Scale         float32         // multiplier for the OS display scale
	Font          []byte          // optional TrueType/OpenType font
	Renderer      string          // graphics API, e.g. "vulkan" or "software"
	Library       string          // SDL3 library path (only with -tags sdl3)
	OnClose       func(*Renderer) // release resources before renderer destruction
}

type windowState struct {
	input
	theme         Theme
	cache         *textCache
	frame         func(*UI)
	scroll, limit float32
}

// Run opens a resizable native window. Call from main, one Run at a time.
func Run(o Options, frame func(*UI)) error {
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
	cache, err := newTextCache(o.Font)
	if err != nil {
		return err
	}
	return run(o, &windowState{theme: theme, cache: cache, frame: frame})
}

func (s *windowState) scrollBy(dy float32) { s.scroll = min(s.limit, max(0, s.scroll+dy)) }

func (s *windowState) tab(reverse bool, height float32) {
	s.input.tab(reverse)
	for _, t := range s.targets {
		if t.id != s.focus {
			continue
		}
		if t.box.Y < 0 {
			s.scrollBy(t.box.Y)
		} else if bottom := t.box.Y + t.box.H; bottom > height {
			s.scrollBy(bottom - height)
		}
		break
	}
}

func (s *windowState) paste(read func() (string, error)) {
	if s.editing() {
		if text, err := read(); err == nil {
			s.send(s.focus, action{text: text})
		}
	}
}

func (s *windowState) editing() bool {
	for _, t := range s.targets {
		if t.id == s.focus && t.edit {
			return true
		}
	}
	return false
}

func (s *windowState) draw(r *Renderer, width, height, scale float32) (closed, editing bool, err error) {
	t := s.theme
	if err = s.cache.resize(t.FontSize * scale); err != nil {
		return
	}
	u := UI{Theme: t, Width: width, Height: height,
		x: t.Padding, y: t.Padding - s.scroll, w: max(0, width-2*t.Padding),
		frameState: &frameState{r: r, input: &s.input, font: s.cache, scale: scale, seen: make(map[string]bool)}}
	c := t.Background
	u.check(r.SetDrawColor(c.R, c.G, c.B, c.A))
	u.check(r.Clear())
	s.frame(&u)
	u.finishColumns()
	u.ended = true
	// A compositor can allow several input updates before one draw (Wayland).
	// Consume queued actions only after widgets have seen them, exactly once.
	clear(s.actions)
	s.limit = max(0, u.y+s.scroll+t.Padding-t.Gap-height)
	s.scroll = min(s.scroll, s.limit)
	s.targets = u.targets
	if !u.seen[s.focus] {
		s.focus = ""
	}
	if !u.seen[s.capture] {
		s.capture = ""
	}
	for _, target := range s.targets {
		if target.id == s.focus {
			editing = target.edit
			break
		}
	}
	return u.closed, editing, u.err
}
