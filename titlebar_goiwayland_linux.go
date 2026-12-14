//go:build goiwayland && !sdl3

package goi

import "github.com/loissascha/goi/internal/window"

type titleBarInput struct {
	drag, consumed    bool
	serial, lastClick uint32
	pressX, pressY    float32
	clicked           bool
	edge              window.Edge
}

func (b *titleBar) resizeEdge(height float32, state WindowState) window.Edge {
	if !b.inside || !state.Resizable || state.Maximized || b.hit() != 0 {
		return 0
	}
	m := b.style.ResizeMargin
	var edge window.Edge
	if b.x < m {
		edge = window.Left
	} else if b.x >= b.bounds.W-m {
		edge = window.Right
	}
	if b.y < m {
		edge |= window.Top
	} else if b.y >= height-m {
		edge |= window.Bottom
	}
	return edge
}

// Pointer events originating in the chrome never enter the widget action
// queue. Conversely, dragging a widget into the title bar keeps its capture.
func (b *titleBar) input(e window.Event, f window.Frame, s *windowState, zoom float32) (consumed, close bool, err error) {
	switch e.Kind {
	case window.Blur, window.Leave:
		if e.Kind == window.Leave {
			b.inside = false
		}
		b.drag, b.consumed, b.clicked = false, false, false
		b.edge, b.pressed = 0, 0
		return false, false, nil
	case window.Motion:
		b.inside, b.x, b.y = true, e.X/zoom, e.Y/zoom
	case window.Press, window.Release, window.Scroll:
	default:
		return false, false, nil
	}
	if b.bounds.H <= 0 || s.capture != "" {
		return false, false, nil
	}
	b.edge = b.resizeEdge(float32(f.Height)/zoom, s.window)
	over := b.inside && (b.y < b.bounds.H || b.edge != 0)
	if !over && !b.consumed {
		return false, false, nil
	}
	s.x, s.y = -1, -1
	switch e.Kind {
	case window.Press:
		b.drag = false
		b.consumed = true
		b.pressed = b.hit()
		if b.edge != 0 {
			b.clicked = false
			f.Window.Resize(e.Serial, b.edge)
		} else if b.pressed == 0 {
			if b.clicked && e.Time-b.lastClick <= 400 && b.nearPress() && s.window.Resizable {
				b.clicked = false
				return true, false, b.toggle(f)
			}
			b.serial, b.lastClick = e.Serial, e.Time
			b.pressX, b.pressY = b.x, b.y
			b.drag, b.clicked = true, true
		} else {
			b.clicked = false
		}
	case window.Motion:
		if b.drag && !b.nearPress() {
			b.drag, b.clicked = false, false
			f.Window.Move(b.serial)
		}
	case window.Release:
		button := b.pressed
		b.consumed, b.drag, b.pressed = false, false, 0
		if button != 0 && button == b.hit() {
			switch button {
			case CloseButton:
				return true, true, nil
			case MinimizeButton:
				return true, false, f.Window.Minimize()
			case MaximizeButton:
				return true, false, b.toggle(f)
			}
		}
	}
	return true, false, nil
}

func (b *titleBar) nearPress() bool {
	dx, dy := b.x-b.pressX, b.y-b.pressY
	return dx*dx+dy*dy <= 16
}

func (b *titleBar) toggle(f window.Frame) error {
	if f.State.Maximized {
		return f.Window.Restore()
	}
	return f.Window.Maximize()
}

func (b *titleBar) cursor(s *windowState) window.Cursor {
	if b.bounds.H > 0 && s.capture == "" {
		if b.hit() != 0 {
			return window.Pointer
		}
		if b.edge != 0 {
			return b.edge.Cursor()
		}
		if b.y < b.bounds.H {
			return window.Default
		}
	}
	return s.waylandCursor()
}
