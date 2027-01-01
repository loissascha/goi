package goi

import (
	"fmt"
	"math"
)

// Scale is the effective number of framebuffer pixels per logical unit.
func (u *UI) Scale() float32 { return positive(u.scale, 1) }

// SnapToPixel rounds a window coordinate to the nearest physical pixel edge.
func (u *UI) SnapToPixel(v float32) float32 {
	s := u.Scale()
	return float32(math.Round(float64(v*s))) / s
}

// SnapRect aligns both edges independently, keeping adjacent tiles flush.
func (u *UI) SnapRect(b Rect) Rect {
	x, y := u.SnapToPixel(b.X), u.SnapToPixel(b.Y)
	return Rect{X: x, Y: y, W: u.SnapToPixel(b.X+b.W) - x, H: u.SnapToPixel(b.Y+b.H) - y}
}

// MeasureText returns logical advance width and line height without advancing
// layout. Explicit newlines are honored. Wrap uses the region's content width.
func (u *UI) MeasureText(text string, style ...LabelStyle) Rect {
	if !u.canDraw() {
		return Rect{}
	}
	var size Rect
	u.textLines(text, u.w, 0, style, func(_ *textCache, _ LabelStyle, _ string, w, h float32) error {
		size.W = max(size.W, w)
		size.H += h
		return nil
	})
	return size
}

// DrawText draws inside window-relative bounds and preserves the canvas clip.
// Single lines are vertically centered. Multiline text starts at the top.
func (u *UI) DrawText(text string, b Rect, style ...LabelStyle) error {
	return u.DrawTextScrolled(text, b, 0, style...)
}

// DrawTextScrolled clips to b and translates text left by scroll logical
// units without cutting off the shaping context before the viewport.
func (u *UI) DrawTextScrolled(text string, b Rect, scroll float32, style ...LabelStyle) error {
	if !u.canDraw() {
		return fmt.Errorf("goi: expired UI")
	}
	if b.W <= 0 || b.H <= 0 || text == "" {
		return nil
	}
	clip := u.visible(b)
	if u.drawing != nil {
		clip = intersectRect(u.canvasClip, clip)
		defer func() { u.check(setCanvasClip(u.r, u.canvasClip)) }()
	}
	if clip.W <= 0 || clip.H <= 0 {
		return nil
	}
	y := b.Y
	return u.textLines(text, b.W, b.H, style, func(face *textCache, s LabelStyle, line string, w, h float32) error {
		row := Rect{X: b.X, Y: y, W: b.W, H: h}
		y += h
		visible := intersectRect(clip, row)
		if visible.H <= 0 {
			return nil
		}
		var offset float32
		switch u.alignment(s.Align) {
		case AlignCenter:
			offset = (w - b.W) / 2
		case AlignRight:
			offset = w - b.W
		}
		return face.draw(u.r, row, visible, line, colorOr(s.Text, u.Theme.Text), u.scale, offset+scroll)
	})
}

// Measurement and drawing use the same glyph advances and line breaks.
func (u *UI) textLines(text string, width, boxHeight float32, style []LabelStyle, visit func(*textCache, LabelStyle, string, float32, float32) error) error {
	s := styled(u.styles().Label, style)
	body := *u
	body.Theme.FontSize = positive(s.FontSize, u.Theme.FontSize)
	face := body.typeface()
	h := positive(s.Height, float32(face.face.Metrics().Height)/(64*u.scale))
	wrapWidth := float32(-1)
	if s.Wrap {
		wrapWidth = width
	}
	lines := body.wrap(text, wrapWidth)
	n := len(lines)
	if s.MaxLines > 0 {
		n = min(n, s.MaxLines)
	}
	if boxHeight > 0 {
		if n == 1 {
			h = boxHeight
		} else if s.Ellipsis {
			n = min(n, max(1, int(boxHeight/h)))
		}
	}
	for i, line := range lines[:n] {
		str := text[line.start:line.end]
		w := face.width(str, u.scale)
		if s.Ellipsis && (w > width || i == n-1 && n < len(lines)) {
			str = body.ellipsize(str, width)
			w = face.width(str, u.scale)
		}
		if err := visit(face, s, str, w, h); err != nil {
			return err
		}
	}
	return nil
}

// DrawRect fills a rectangle with an optional corner radius.
func (u *UI) DrawRect(b Rect, c Color, radius ...float32) error {
	return u.DrawPaint(Solid(c), b, radius...)
}

// DrawBorder strokes the inside of a rectangle without painting its center.
func (u *UI) DrawBorder(b Rect, c Color, width float32, radius ...float32) error {
	if !u.canDraw() {
		return fmt.Errorf("goi: expired UI")
	}
	if b.W <= 0 || b.H <= 0 || width <= 0 {
		return nil
	}
	return u.panelBorder(b, option(radius), width, c)
}

// DrawCircle fills a circle centered at center, in window coordinates.
func (u *UI) DrawCircle(center Point, radius float32, c Color) error {
	if !u.canDraw() {
		return fmt.Errorf("goi: expired UI")
	}
	if radius <= 0 {
		return nil
	}
	// Increase tessellation for larger circles and high-DPI displays.
	n := min(512, max(16, int(math.Ceil(math.Pi*math.Sqrt(2*float64(radius*u.scale))))))
	vertices := make([]Vertex, n+1)
	indices := make([]int32, n*3)
	color := floatColor(c)
	vertices[0] = Vertex{Position: center, Color: color}
	for i := range n {
		y, x := math.Sincos(2 * math.Pi * float64(i) / float64(n))
		vertices[i+1] = Vertex{Position: Point{X: center.X + radius*float32(x), Y: center.Y + radius*float32(y)}, Color: color}
		indices[3*i+1], indices[3*i+2] = int32(i+1), int32((i+1)%n+1)
	}
	return u.r.RenderGeometry(nil, vertices, indices)
}

// DrawLine draws a segment with flat ends and a logical width.
func (u *UI) DrawLine(from, to Point, c Color, width float32) error {
	if !u.canDraw() {
		return fmt.Errorf("goi: expired UI")
	}
	dx, dy := to.X-from.X, to.Y-from.Y
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if width <= 0 || length == 0 {
		return nil
	}
	x, y := -dy*width/(2*length), dx*width/(2*length)
	vertex := func(p Point, sign float32) Vertex {
		return Vertex{Position: Point{X: p.X + sign*x, Y: p.Y + sign*y}, Color: floatColor(c)}
	}
	return u.r.RenderGeometry(nil, []Vertex{vertex(from, 1), vertex(to, 1), vertex(to, -1), vertex(from, -1)}, []int32{0, 1, 2, 0, 2, 3})
}
