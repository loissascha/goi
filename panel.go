package goi

// PanelStyle describes a panel's fill, border, corner radius and interior spacing.
// Background defaults to Theme.PanelColor(); use Solid(c) for a custom color
// or Solid(Color{}) for transparency.
type PanelStyle struct {
	Shadow          Shadow // Painted outside the panel without changing layout.
	Background      Paint
	BorderColor     Color
	BorderWidth     float32 // Drawn inside the panel without affecting layout. Zero disables it.
	Radius, Padding float32
	// Nonzero axis overrides replace Padding. A negative override removes it.
	PaddingX, PaddingY, MinHeight float32
	Heading                       LabelStyle // GroupBox only.
	HeadingIcon                   *Icon
	HeadingSeparator              Color
}

// Panel lays out a padded stack and sizes its background to the contents.
// Children share input and IDs with the parent and receive a copy of its theme.
// The radius rounds the background and border. Use padding to keep children
// clear of the border and corners.
// Canvas drawing runs after layout, before the outermost Panel returns.
func (u *UI) Panel(style PanelStyle, layout func(*UI)) {
	u.panel(style, dimension(style.PaddingX, style.Padding), layout)
}

func (u *UI) panel(style PanelStyle, horizontalPadding float32, layout func(*UI)) {
	if !u.valid() {
		return
	}
	u.finishColumns()
	if style.Background.kind == 0 {
		style.Background = Solid(u.Theme.PanelColor())
	}
	pad := max(0, dimension(style.PaddingY, style.Padding))
	left := min(max(0, horizontalPadding), u.w/2)
	w := u.w - 2*left
	b := Rect{X: u.x, Y: u.y, W: u.w}
	body := u.child(u.x+left, u.y+pad, w, u.bottom-pad, u.view)
	if u.preferred != nil {
		body.preferred = new(float32)
	}

	// Reserve the background's place in paint order. Only drawing waits for
	// the final height; layout and input run once, including nested panels.
	outer := u.pending == nil
	u.pending = append(u.pending, func() {
		if s := style.Shadow; s.Color.A != 0 {
			outer := s
			outer.Spread += max(0, s.Blur)
			u.canvas(outer.bounds(b), func(_ *Renderer, _ Rect) error { return u.DrawShadow(b, style.Radius, s) })
		}
		u.canvas(b, func(_ *Renderer, b Rect) error { return u.DrawPaint(style.Background, b, style.Radius) })
	})
	layout(&body)
	body.finishColumns()
	if body.preferred != nil {
		u.prefer(*body.preferred + 2*max(0, horizontalPadding))
	}
	body.finished = true
	b.H = max(style.MinHeight, 2*pad+max(0, body.y-b.Y-pad-body.trailingGap))
	style.BorderColor = colorOr(style.BorderColor, u.Theme.Border)
	if style.BorderWidth > 0 && style.BorderColor.A > 0 {
		u.canvas(b, func(_ *Renderer, b Rect) error {
			return u.panelBorder(b, style.Radius, style.BorderWidth, style.BorderColor)
		})
	}
	u.y += b.H + u.Theme.Gap
	u.trailingGap = u.Theme.Gap
	if outer {
		draws := u.pending
		u.pending = nil
		for _, draw := range draws {
			draw()
		}
	}
}

func (u *UI) panelBorder(b Rect, radius, width float32, c Color) error {
	limit := min(b.W, b.H) / 2
	if width >= limit {
		return u.drawPaint(Solid(c), b, radius)
	}
	radius = max(0, min(radius, limit))
	inset := Rect{X: b.X + width, Y: b.Y + width, W: b.W - 2*width, H: b.H - 2*width}
	outer := roundedPoints(b, radius)
	inner := roundedPoints(inset, max(0, radius-width))

	// Join corresponding perimeter points, skipping the center of each fan.
	// A hollow strip preserves transparent backgrounds and image fitting.
	const n = len(outer) - 1
	var vertices [2 * n]Vertex
	var indices [6 * n]int32
	color := floatColor(c)
	for i := range n {
		vertices[2*i] = Vertex{Position: outer[i+1], Color: color}
		vertices[2*i+1] = Vertex{Position: inner[i+1], Color: color}
		a, b := int32(2*i), int32(2*((i+1)%n))
		copy(indices[6*i:], []int32{a, b, b + 1, a, b + 1, a + 1})
	}
	return u.r.RenderGeometry(nil, vertices[:], indices[:])
}
