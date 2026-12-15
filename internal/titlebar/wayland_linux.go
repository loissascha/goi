//go:build goiwayland && !sdl3

package titlebar

import "github.com/loissascha/goi/internal/backend/wayland"

type titleBarInput struct {
	drag, consumed    bool
	serial, lastClick uint32
	pressX, pressY    float32
	clicked           bool
	edge              wayland.Edge
}

func (b *Bar) resizeEdge(height float32) wayland.Edge {
	if !b.inside || !b.resizable || b.maximized || b.Hit() != 0 {
		return 0
	}
	m := b.style.ResizeMargin
	var edge wayland.Edge
	if b.x < m {
		edge = wayland.Left
	} else if b.x >= b.Bounds.W-m {
		edge = wayland.Right
	}
	if b.y < m {
		edge |= wayland.Top
	} else if b.y >= height-m {
		edge |= wayland.Bottom
	}
	return edge
}

// Pointer events originating in the chrome never enter the widget action
// queue. Conversely, dragging a widget into the title bar keeps its capture.
func (b *Bar) Input(e wayland.Event, f wayland.Frame, captured bool, zoom float32) (consumed, close bool, err error) {
	switch e.Kind {
	case wayland.Blur, wayland.Leave:
		if e.Kind == wayland.Leave {
			b.inside = false
		}
		b.drag, b.consumed, b.clicked = false, false, false
		b.edge, b.Pressed = 0, 0
		return false, false, nil
	case wayland.Motion:
		b.inside, b.x, b.y = true, e.X/zoom, e.Y/zoom
	case wayland.Press, wayland.Release, wayland.Scroll:
	default:
		return false, false, nil
	}
	if b.Bounds.H <= 0 || captured {
		return false, false, nil
	}
	b.edge = b.resizeEdge(float32(f.Height) / zoom)
	over := b.inside && (b.y < b.Bounds.H || b.edge != 0)
	if !over && !b.consumed {
		return false, false, nil
	}

	switch e.Kind {
	case wayland.Press:
		b.drag = false
		b.consumed = true
		b.Pressed = b.Hit()
		if b.edge != 0 {
			b.clicked = false
			f.Window.Resize(e.Serial, b.edge)
		} else if b.Pressed == 0 {
			if b.clicked && e.Time-b.lastClick <= 400 && b.nearPress() && b.resizable {
				b.clicked = false
				return true, false, b.toggle(f)
			}
			b.serial, b.lastClick = e.Serial, e.Time
			b.pressX, b.pressY = b.x, b.y
			b.drag, b.clicked = true, true
		} else {
			b.clicked = false
		}
	case wayland.Motion:
		if b.drag && !b.nearPress() {
			b.drag, b.clicked = false, false
			f.Window.Move(b.serial)
		}
	case wayland.Release:
		button := b.Pressed
		b.consumed, b.drag, b.Pressed = false, false, 0
		if button != 0 && button == b.Hit() {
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

func (b *Bar) nearPress() bool {
	dx, dy := b.x-b.pressX, b.y-b.pressY
	return dx*dx+dy*dy <= 16
}

func (b *Bar) toggle(f wayland.Frame) error {
	if f.State.Maximized {
		return f.Window.Restore()
	}
	return f.Window.Maximize()
}

func (b *Bar) Cursor(captured bool, fallback func() wayland.Cursor) wayland.Cursor {
	if b.Bounds.H > 0 && !captured {
		if b.Hit() != 0 {
			return wayland.Pointer
		}
		if b.edge != 0 {
			return b.edge.Cursor()
		}
		if b.y < b.Bounds.H {
			return wayland.Default
		}
	}
	return fallback()
}
