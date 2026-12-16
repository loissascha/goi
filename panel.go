package goi

// PanelStyle describes a panel's fill, corner radius and interior spacing.
// The zero background uses Theme.Surface; use Solid(Color{}) for transparency.
type PanelStyle struct {
	Background      Paint
	Radius, Padding float32
}

// Panel lays out a padded stack and sizes its background to the contents.
// Children share input and IDs with the parent and receive a copy of its theme.
// The radius rounds the background; padding keeps children away from corners.
// Canvas drawing runs after layout, before the outermost Panel returns.
func (u *UI) Panel(style PanelStyle, layout func(*UI)) {
	if !u.valid() {
		return
	}
	u.finishColumns()
	if style.Background.kind == 0 {
		style.Background = Solid(u.Theme.Surface)
	}
	pad := max(0, style.Padding)
	left := min(pad, u.w/2)
	w := u.w - 2*left
	b := Rect{X: u.x, Y: u.y, W: u.w}
	body := UI{Theme: u.Theme, Width: w, Height: u.Height, x: u.x + left, y: u.y + pad, w: w, view: u.view, frameState: u.frameState}

	// Reserve the background's place in paint order. Only drawing waits for
	// the final height; layout and input run once, including nested panels.
	outer := u.pending == nil
	u.pending = append(u.pending, func() {
		u.canvas(b, func(_ *Renderer, b Rect) error { return u.DrawPaint(style.Background, b, style.Radius) })
	})
	layout(&body)
	body.finishColumns()
	body.finished = true
	b.H = 2*pad + max(0, body.y-b.Y-pad-body.Theme.Gap)
	u.y += b.H + u.Theme.Gap
	if outer {
		draws := u.pending
		u.pending = nil
		for _, draw := range draws {
			draw()
		}
	}
}
