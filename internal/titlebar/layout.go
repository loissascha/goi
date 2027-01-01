//go:build !sdl3

// Package titlebar owns the geometry and pointer capture for client decorations.
package titlebar

import (
	"fmt"
	"math"

	"github.com/loissascha/goi/internal/appearance"
)

type Rect struct{ X, Y, W, H float32 }
type Button = appearance.Button

const (
	MinimizeButton = appearance.Minimize
	MaximizeButton = appearance.Maximize
	CloseButton    = appearance.Close
)

type Control struct {
	Button Button
	Bounds Rect
}

type Style struct {
	Height, Padding, ResizeMargin                      float32
	ButtonWidth, ButtonHeight, ButtonGap, ButtonRadius float32
	Left, Right                                        []Button
}

type Bar struct {
	titleBarInput
	updateButtons        func()
	style                Style
	Bounds, Content      Rect
	Buttons              [3]Control
	Count                int
	x, y                 float32
	inside               bool
	Pressed              Button
	resizable, maximized bool
}

func New(s Style, scale float32, maxHeight int) (Bar, int, error) {
	b := Bar{style: s}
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
	for _, group := range [][]Button{s.Left, s.Right} {
		for _, button := range group {
			if button < MinimizeButton || button > CloseButton || seen[button] {
				return b, 0, fmt.Errorf("goi: invalid or duplicate window button %d", button)
			}
			seen[button] = true
		}
	}
	scaled := float64(s.Height * scale)
	if !(scaled > 0 && scaled <= 32768) {
		return b, 0, fmt.Errorf("goi: invalid scaled title bar height")
	}
	height := max(1, int(math.Round(scaled)))
	if maxHeight > math.MaxInt32-height {
		return b, 0, fmt.Errorf("goi: title bar exceeds surface limits")
	}
	return b, height, nil
}

// Use the very same rectangles for drawing and hit testing. Shrink the
// controls as a group when the desktop grants less than the requested width.
func (b *Bar) Layout(width, height float32, resizable, maximized bool) {
	b.resizable, b.maximized = resizable, maximized
	b.Bounds = Rect{W: width, H: height}
	b.Count = 0
	if height <= 0 {
		b.Pressed, b.titleBarInput = 0, titleBarInput{}
		return
	}
	if b.updateButtons != nil {
		b.updateButtons()
	}
	s := b.style
	left := 0
	for side, group := range [][]Button{s.Left, s.Right} {
		for _, button := range group {
			if button == MaximizeButton && !b.resizable {
				continue
			}
			b.Buttons[b.Count] = Control{Button: button}
			b.Count++
		}
		if side == 0 {
			left = b.Count
		}
	}
	pad := min(s.Padding, width/6)
	step := min(s.ButtonWidth+s.ButtonGap, (width-2*pad)/float32(max(1, b.Count)))
	w, h := min(s.ButtonWidth, step), min(s.ButtonHeight, height)
	for i := 0; i < b.Count; i++ {
		x := pad + float32(i)*step
		if i >= left {
			x = width - pad - w - float32(b.Count-i-1)*step
		}
		b.Buttons[i].Bounds = Rect{X: x, Y: (height - h) / 2, W: w, H: h}
	}
	x := pad + float32(left)*step
	b.Content = Rect{X: x, W: max(0, width-2*pad-float32(b.Count)*step), H: height}
}

func (b *Bar) Hit() Button {
	if b.inside {
		return b.buttonAt(b.x, b.y)
	}
	return 0
}

func (b *Bar) buttonAt(x, y float32) Button {
	for _, button := range b.Buttons[:b.Count] {
		if contains(button.Bounds, x, y) {
			return button.Button
		}
	}
	return 0
}

func contains(r Rect, x, y float32) bool { return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H }
