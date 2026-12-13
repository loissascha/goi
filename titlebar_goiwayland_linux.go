//go:build goiwayland && !sdl3

package goi

import (
	"fmt"
	"math"

	"github.com/loissascha/goi/internal/window"
)

type titleBar struct {
	style             TitleBarStyle
	bounds, content   Rect
	buttons           [3]ButtonContext
	count             int
	x, y              float32
	inside            bool
	pressed           WindowButton
	drag, consumed    bool
	serial, lastClick uint32
	pressX, pressY    float32
	clicked           bool
	edge              window.Edge
}

func newTitleBar(o Options, theme Theme) (titleBar, int, error) {
	b := titleBar{style: DefaultTitleBar(theme)}
	if o.TitleBar != nil {
		b.style = *o.TitleBar
	}
	s := b.style
	if o.Decorations > DecorationsClient {
		return b, 0, fmt.Errorf("goi: unknown decoration mode")
	}
	for _, v := range []float32{s.Height, s.Padding, s.ResizeMargin, s.ButtonWidth, s.ButtonHeight, s.ButtonGap, s.ButtonRadius} {
		if !(v >= 0 && v <= 4096) {
			return b, 0, fmt.Errorf("goi: invalid title bar dimension")
		}
	}
	if s.Height < 1 || s.ButtonHeight > s.Height || s.ResizeMargin >= s.Height/2 ||
		(len(s.Left)+len(s.Right) > 0 && (s.ButtonWidth < 1 || s.ButtonHeight < 1)) {
		return b, 0, fmt.Errorf("goi: invalid title bar or button size")
	}
	var seen [4]bool
	for _, group := range [][]WindowButton{s.Left, s.Right} {
		for _, button := range group {
			if button < MinimizeButton || button > CloseButton || seen[button] {
				return b, 0, fmt.Errorf("goi: invalid or duplicate window button %d", button)
			}
			seen[button] = true
		}
	}
	scaled := float64(s.Height * o.Scale)
	if !(scaled > 0 && scaled <= 32768) {
		return b, 0, fmt.Errorf("goi: invalid scaled title bar height")
	}
	height := max(1, int(math.Round(scaled)))
	if max(o.Height, o.MinHeight, o.MaxHeight) > math.MaxInt32-height {
		return b, 0, fmt.Errorf("goi: title bar exceeds surface limits")
	}
	return b, height, nil
}

// Use the very same rectangles for drawing and hit testing. Shrink the
// controls as a group when the desktop grants less than the requested width.
func (b *titleBar) layout(width, height float32, state WindowState) {
	b.bounds = Rect{W: width, H: height}
	b.count = 0
	if height <= 0 {
		b.pressed, b.drag, b.consumed, b.clicked, b.edge = 0, false, false, false, 0
		return
	}
	s := b.style
	left := 0
	for side, group := range [][]WindowButton{s.Left, s.Right} {
		for _, button := range group {
			if button == MaximizeButton && !state.Resizable {
				continue
			}
			b.buttons[b.count] = ButtonContext{Button: button}
			b.count++
		}
		if side == 0 {
			left = b.count
		}
	}
	pad := min(s.Padding, width/6)
	step := min(s.ButtonWidth+s.ButtonGap, (width-2*pad)/float32(max(1, b.count)))
	w, h := min(s.ButtonWidth, step), min(s.ButtonHeight, height)
	for i := 0; i < b.count; i++ {
		x := pad + float32(i)*step
		if i >= left {
			x = width - pad - w - float32(b.count-i-1)*step
		}
		b.buttons[i].Bounds = Rect{X: x, Y: (height - h) / 2, W: w, H: h}
	}
	x := pad + float32(left)*step
	b.content = Rect{X: x, W: max(0, width-2*pad-float32(b.count)*step), H: height}
}

func (b *titleBar) hit() WindowButton {
	if b.inside {
		for _, button := range b.buttons[:b.count] {
			if contains(button.Bounds, b.x, b.y) {
				return button.Button
			}
		}
	}
	return 0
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
