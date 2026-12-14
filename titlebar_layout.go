//go:build !sdl3 && ((linux && goiwayland) || (darwin && goicocoa))

package goi

import (
	"fmt"
	"math"
)

type titleBar struct {
	titleBarInput
	style           TitleBarStyle
	bounds, content Rect
	buttons         [3]ButtonContext
	count           int
	x, y            float32
	inside          bool
	pressed         WindowButton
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
		b.pressed, b.titleBarInput = 0, titleBarInput{}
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
		return b.buttonAt(b.x, b.y)
	}
	return 0
}

func (b *titleBar) buttonAt(x, y float32) WindowButton {
	for _, button := range b.buttons[:b.count] {
		if contains(button.Bounds, x, y) {
			return button.Button
		}
	}
	return 0
}
