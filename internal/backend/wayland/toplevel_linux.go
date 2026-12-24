//go:build !android && !sdl3 && (goiwayland || !goix11)

package wayland

import (
	"errors"
	"io"

	"github.com/loissascha/goi/internal/backend/linuxui"
)

type State = linuxui.State

// Toplevel operations are requests. Only configure events change State.
type Toplevel struct{ c *client }

// Move and Resize require the serial from the initiating button press.
func (t Toplevel) Move(serial uint32) {
	if t.c.seat != 0 {
		t.c.send(t.c.top, 5, t.c.seat, serial)
	}
}

type Edge = linuxui.Edge

const (
	Top    = linuxui.Top
	Bottom = linuxui.Bottom
	Left   = linuxui.Left
	Right  = linuxui.Right
)

func (t Toplevel) Resize(serial uint32, edge Edge) {
	if t.c.seat != 0 && edge != 0 {
		t.c.send(t.c.top, 6, t.c.seat, serial, uint32(edge))
	}
}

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
	c.geometry = o
	// Without a decoration object xdg-shell clients own their decorations.
	// Don't negotiate in forced mode: the server could override a preference.
	c.clientSide = o.ForceClient || c.decorations == 0
	if !c.clientSide {
		c.decoration = c.id()
		c.send(c.decorations, 1, c.decoration, c.top)
		c.send(c.decoration, 1, 2) // prefer server-side
	}
	c.frame.BarHeight = c.titleHeight()
	c.frame.Height += c.frame.BarHeight
	c.sendLimits(false)
	if o.Maximized {
		c.frame.Window.Maximize()
	}
	if o.Fullscreen {
		c.frame.Window.SetFullscreen(true)
	}
}

func (c *client) titleHeight() int {
	if c.clientSide && !c.frame.State.Fullscreen {
		return c.geometry.BarHeight
	}
	return 0
}

func (c *client) sendLimits(reset bool) {
	o := c.geometry
	bar := c.frame.BarHeight
	minH, maxH := o.MinHeight, o.MaxHeight
	if bar > 0 {
		minH = bar + max(1, minH)
	}
	if maxH > 0 {
		maxH += bar
	}
	if reset || o.MinWidth != 0 || minH != 0 {
		c.send(c.top, 8, o.MinWidth, minH)
	}
	if reset || o.MaxWidth != 0 || maxH != 0 {
		c.send(c.top, 7, o.MaxWidth, maxH)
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
	c.pendingSuspended = false
	for i := 3; i < len(m)/4; i++ {
		switch m.word(i) {
		case 1:
			state.Maximized = true
		case 2:
			state.Fullscreen = true
		case 4:
			state.Focused = true
		case 9:
			c.pendingSuspended = true
		}
	}
	c.pendingWidth, c.pendingHeight, c.pendingState = w, h, &state
	return nil
}

// Apply all pending role state atomically at xdg_surface.configure. A zero
// dimension lets the client choose, including on return from fullscreen.
func (c *client) applyConfigure() {
	f := &c.frame
	if c.pendingMode != 0 {
		c.clientSide = c.pendingMode == 1
		c.pendingMode = 0
	}
	if !f.State.Maximized && !f.State.Fullscreen {
		c.normalWidth, c.normalHeight = f.Width, f.Height-f.BarHeight
	}
	if c.pendingState != nil {
		f.State = *c.pendingState
		if c.suspended != c.pendingSuspended {
			c.suspended = c.pendingSuspended
			if c.suspended {
				c.inhibitIdle(false)
			}
			if c.geometry.Suspend != nil {
				c.geometry.Suspend(c.suspended)
			}
		}
	}
	if bar := c.titleHeight(); bar != f.BarHeight {
		f.Height += bar - f.BarHeight
		f.BarHeight = bar
		c.sendLimits(true)
	}
	if c.pendingState != nil {
		if !f.State.Fullscreen && !f.State.Maximized {
			f.Width, f.Height = c.normalWidth, c.normalHeight+f.BarHeight
		}
		if c.pendingWidth > 0 {
			f.Width = c.pendingWidth
		}
		if c.pendingHeight > 0 {
			f.Height = c.pendingHeight
		}
		c.pendingState = nil
	}
	f.Height = max(1, f.Height)
	f.BarHeight = min(f.BarHeight, f.Height-1)
	c.configured = true
}
