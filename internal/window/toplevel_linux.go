//go:build goiwayland && !sdl3

package window

import (
	"errors"
	"io"
)

type State struct {
	Maximized, Fullscreen, Focused bool
}

// Toplevel operations are requests. Only configure events change State.
type Toplevel struct{ c *client }

func (t Toplevel) SetTitle(title string) error {
	t.c.send(t.c.top, 2, title)
	return t.c.err
}
func (t Toplevel) Minimize() error {
	t.c.send(t.c.top, 13)
	return t.c.err
}
func (t Toplevel) Maximize() error {
	t.c.send(t.c.top, 9)
	return t.c.err
}
func (t Toplevel) Restore() error {
	if t.c.frame.State.Fullscreen {
		t.c.send(t.c.top, 12)
	}
	t.c.send(t.c.top, 10)
	return t.c.err
}
func (t Toplevel) SetFullscreen(enabled bool) error {
	if enabled {
		t.c.send(t.c.top, 11, 0)
	} else {
		t.c.send(t.c.top, 12)
	}
	return t.c.err
}

func (c *client) initToplevel(o Options) {
	c.frame.Window = Toplevel{c}
	c.normalWidth, c.normalHeight = o.Width, o.Height
	if o.MinWidth != 0 || o.MinHeight != 0 {
		c.send(c.top, 8, o.MinWidth, o.MinHeight)
	}
	if o.MaxWidth != 0 || o.MaxHeight != 0 {
		c.send(c.top, 7, o.MaxWidth, o.MaxHeight)
	}
	if o.Maximized {
		c.frame.Window.Maximize()
	}
	if o.Fullscreen {
		c.frame.Window.SetFullscreen(true)
	}
}

func (c *client) configureTop(m message) error {
	if len(m) < 12 || m.word(2) != uint32(len(m)-12) {
		return io.ErrUnexpectedEOF
	}
	w, h := int(int32(m.word(0))), int(int32(m.word(1)))
	if w < 0 || h < 0 {
		return errors.New("negative toplevel dimensions")
	}
	var state State
	for i := 3; i < len(m)/4; i++ {
		switch m.word(i) {
		case 1:
			state.Maximized = true
		case 2:
			state.Fullscreen = true
		case 4:
			state.Focused = true
		}
	}
	c.pendingWidth, c.pendingHeight, c.pendingState = w, h, &state
	return nil
}

// Apply all pending role state atomically at xdg_surface.configure. A zero
// dimension lets the client choose, including on return from fullscreen.
func (c *client) applyConfigure() {
	f := &c.frame
	if c.pendingState != nil {
		before := f.State
		f.State = *c.pendingState
		if !before.Maximized && !before.Fullscreen {
			c.normalWidth, c.normalHeight = f.Width, f.Height
		}
		if !f.State.Fullscreen && !f.State.Maximized {
			f.Width, f.Height = c.normalWidth, c.normalHeight
		}
		if c.pendingWidth > 0 {
			f.Width = c.pendingWidth
		}
		if c.pendingHeight > 0 {
			f.Height = c.pendingHeight
		}
		c.pendingState = nil
	}
	c.configured = true
}
