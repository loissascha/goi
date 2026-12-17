//go:build (goiwayland || goix11) && !sdl3

package titlebar

import "github.com/loissascha/goi/internal/backend/linuxui"

type titleBarInput struct {
	drag, consumed    bool
	serial, lastClick uint32
	pressX, pressY    float32
	clicked           bool
	edge              linuxui.Edge
}

func (b *Bar) resizeEdge(height float32) linuxui.Edge {
	if !b.inside || !b.resizable || b.maximized || b.Hit() != 0 {
		return 0
	}
	m := b.style.ResizeMargin
	var edge linuxui.Edge
	if b.x < m {
		edge = linuxui.Left
	} else if b.x >= b.Bounds.W-m {
		edge = linuxui.Right
	}
	if b.y < m {
		edge |= linuxui.Top
	} else if b.y >= height-m {
		edge |= linuxui.Bottom
	}
	return edge
}

// Pointer events originating in the chrome never enter the widget action
// queue. Conversely, dragging a widget into the title bar keeps its capture.
func (b *Bar) Input(e linuxui.Event, f linuxui.Frame, captured bool, zoom float32) (consumed, close bool, err error) {
	switch e.Kind {
	case linuxui.Blur, linuxui.Leave:
		if e.Kind == linuxui.Leave {
			b.inside = false
		}
		b.drag, b.consumed, b.clicked = false, false, false
		b.edge, b.Pressed = 0, 0
		return false, false, nil
	case linuxui.Motion:
		b.inside, b.x, b.y = true, e.X/zoom, e.Y/zoom
	case linuxui.Press, linuxui.Release, linuxui.Scroll:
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
	case linuxui.Press:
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
	case linuxui.Motion:
		if b.drag && !b.nearPress() {
			b.drag, b.clicked = false, false
			f.Window.Move(b.serial)
		}
	case linuxui.Release:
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

func (b *Bar) toggle(f linuxui.Frame) error {
	if f.State.Maximized {
		return f.Window.Restore()
	}
	return f.Window.Maximize()
}

func (b *Bar) Cursor(captured bool, fallback func() linuxui.Cursor) linuxui.Cursor {
	if b.Bounds.H > 0 && !captured {
		if b.Hit() != 0 {
			return linuxui.Pointer
		}
		if b.edge != 0 {
			return b.edge.Cursor()
		}
		if b.y < b.Bounds.H {
			return linuxui.Default
		}
	}
	return fallback()
}
