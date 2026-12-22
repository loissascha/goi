package goi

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
	FitContent                  bool // Fit the stack to its widest child unless ContentWidth is set.
	HorizontalAlign             TextAlign
	VerticalAlign               VerticalAlign
}

// Box lays out one stack without padding, decoration or a new ID scope.
// FitContent and automatic vertical alignment use the previous frame's
// measurements in declaration order. A change requests another frame.
// Supply explicit dimensions for exact positioning on the first frame.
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
	var widthSlot, heightSlot measureSlot
	fit := s.FitContent && s.ContentWidth <= 0
	if fit {
		widthSlot, contentWidth = u.previous(w)
	}
	contentWidth = min(w, contentWidth)
	x := b.X
	switch u.alignment(s.HorizontalAlign) {
	case AlignCenter:
		x += (w - contentWidth) / 2
	case AlignRight:
		x += w - contentWidth
	}
	if b.H <= 0 {
		b.H = s.ContentHeight
	}
	h := s.ContentHeight
	if b.H > 0 && h <= 0 && s.VerticalAlign != AlignTop {
		heightSlot, h = u.previous(b.H)
	}
	y := b.Y
	free := max(0, b.H-max(h, 0))
	switch s.VerticalAlign {
	case AlignMiddle:
		y += free / 2
	case AlignBottom:
		y += free
	}
	// Keep the measurement independent of last frame's offset, even when
	// children use AvailableHeight to fill the region.
	space := b.H
	if s.ContentHeight > 0 {
		space = min(space, s.ContentHeight)
	}
	view, bottom := u.view, u.bottom
	if b.H > 0 {
		view = &viewport{box: b, clip: u.visible(b), parent: u.view}
		bottom = y + space
	}
	body := u.child(x, y, contentWidth, bottom, view)
	if fit || (u.preferred != nil && s.Width <= 0 && s.ContentWidth <= 0) {
		body.preferred = new(float32)
	}
	layout(&body)
	body.finishColumns()
	body.finished = true
	natural := s.ContentWidth
	if body.preferred != nil {
		natural = *body.preferred
		u.record(widthSlot, natural)
	}
	u.prefer(positive(s.Width, natural))
	if b.H > 0 {
		u.record(heightSlot, max(0, body.y-y-body.trailingGap))
		u.y += b.H + u.Theme.Gap
		u.trailingGap = u.Theme.Gap
	} else if body.y != u.y {
		u.y, u.trailingGap = body.y, body.trailingGap
	}
}
