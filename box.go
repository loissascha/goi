package goi

import "math"

// VerticalAlign positions a stack within a fixed-height Box.
type VerticalAlign uint8

const (
	AlignTop VerticalAlign = iota
	AlignMiddle
	AlignBottom
)

// BoxStyle sizes a transparent region and positions its children as one stack.
// Width defaults to the available width; ContentWidth defaults to Width.
// Both shrink to fit. HorizontalAlign defaults to the layout's starting edge.
// Height defaults to fitting the stack. A positive Height clips overflow.
// ContentHeight optionally reserves a known stack height for immediate alignment.
type BoxStyle struct {
	Width, Height               float32
	ContentWidth, ContentHeight float32
	HorizontalAlign             TextAlign
	VerticalAlign               VerticalAlign
}

// Box lays out one stack without padding, decoration or a new ID scope.
// With automatic content height, middle and bottom alignment use the previous
// frame's measurement in declaration order. A change requests another frame.
// Supply ContentHeight for exact positioning on the first frame.
func (u *UI) Box(style BoxStyle, layout func(*UI)) {
	w := style.ContentWidth
	if w <= 0 {
		w = u.w
	}
	u.box(style, w, layout)
}

func (u *UI) box(s BoxStyle, contentWidth float32, layout func(*UI)) {
	if !u.valid() {
		return
	}
	u.finishColumns()
	w := u.w
	if s.Width > 0 {
		w = min(w, s.Width)
	}
	b := Rect{X: u.rowX(Rect{X: u.x, W: u.w}, u.x, w), Y: u.y, W: w, H: s.Height}
	contentWidth = min(w, contentWidth)
	x := b.X
	switch u.alignment(s.HorizontalAlign) {
	case AlignCenter:
		x += (w - contentWidth) / 2
	case AlignRight:
		x += w - contentWidth
	}
	if b.H <= 0 && s.ContentHeight <= 0 {
		u.WithTheme(u.Theme, func(body *UI) {
			body.x, body.w, body.Width = x, contentWidth, contentWidth
			layout(body)
		})
		return
	}
	if b.H <= 0 {
		b.H = s.ContentHeight
	}
	h := s.ContentHeight
	slot := -1
	if h <= 0 && s.VerticalAlign != AlignTop && u.window != nil {
		// Reserve before layout: nested boxes can grow the slice.
		slot = u.measuredBoxes
		u.measuredBoxes++
		if slot == len(u.window.boxHeights) {
			u.window.boxHeights = append(u.window.boxHeights, b.H)
		}
		h = u.window.boxHeights[slot]
	}
	offset := func(height float32) float32 {
		free := max(0, b.H-height)
		switch s.VerticalAlign {
		case AlignMiddle:
			return free / 2
		case AlignBottom:
			return free
		}
		return 0
	}
	y := b.Y + offset(h)
	// Keep the measurement independent of last frame's offset, even when
	// children use AvailableHeight to fill the region.
	space := b.H
	if s.ContentHeight > 0 {
		space = min(space, s.ContentHeight)
	}
	view := &viewport{box: b, clip: u.visible(b), parent: u.view}
	body := u.child(x, y, contentWidth, y+space, view)
	layout(&body)
	body.finishColumns()
	body.finished = true
	if slot >= 0 {
		measured := max(0, body.y-y-body.Theme.Gap)
		// Subtracting fractional window coordinates can introduce rounding
		// noise. Don't keep an on-demand window awake for subpixel drift.
		if math.Abs(float64(measured-h)) > 0.001 {
			u.window.boxHeights[slot] = measured
		}
		if offset(u.window.boxHeights[slot]) != offset(h) {
			u.RequestRedraw()
		}
	}
	u.y += b.H + u.Theme.Gap
}
