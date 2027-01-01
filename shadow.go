package goi

import "errors"

var errExpiredShadow = errors.New("goi: expired UI")

// Shadow draws a solid core with a soft edge. Distances are logical units.
type Shadow struct {
	Color        Color
	Offset       Point
	Blur, Spread float32
}

// Elevation returns a theme-sensitive shadow. Levels above 5 use level 5.
func (t Theme) Elevation(level int) Shadow {
	if level <= 0 {
		return Shadow{}
	}
	n := float32(min(level, 5))
	alpha := 36 + int(n)*6
	if contrast(t.Background).R > 127 {
		alpha += 40
	}
	return Shadow{Color: Color{A: uint8(alpha)}, Offset: Point{Y: 2 * n}, Blur: 3*n + 2}
}

func (s Shadow) bounds(b Rect) Rect {
	b.X += s.Offset.X - s.Spread
	b.Y += s.Offset.Y - s.Spread
	b.W += 2 * s.Spread
	b.H += 2 * s.Spread
	return b
}

// DrawShadow paints behind a rounded rectangle. Draw its fill afterwards.
// The shadow respects the current clip and does not change hit testing.
func (u *UI) DrawShadow(b Rect, radius float32, s Shadow) error {
	if !u.canDraw() {
		return errExpiredShadow
	}
	if s.Color.A == 0 || b.W <= 0 || b.H <= 0 {
		return nil
	}
	b = s.bounds(b)
	if b.W <= 0 || b.H <= 0 {
		return nil
	}
	r := max(0, min(radius+s.Spread, b.W/2, b.H/2))
	if s.Blur <= 0 {
		return u.DrawPaint(Solid(s.Color), b, r)
	}
	// A fan and two concentric strips approximate the falloff at a
	// constant geometry cost regardless of the area or framebuffer scale.
	const n = 20
	var vertices [1 + 3*n]Vertex
	var indices [3*n + 12*n]int32
	c := floatColor(s.Color)
	vertices[0] = Vertex{Position: Point{X: b.X + b.W/2, Y: b.Y + b.H/2}, Color: c}
	for ring, weight := range [...]float32{1, .28, 0} {
		d := s.Blur * float32(ring) / 2
		points := roundedPoints(Rect{X: b.X - d, Y: b.Y - d, W: b.W + 2*d, H: b.H + 2*d}, r+d)
		color := c
		color.A *= weight
		for i := range n {
			a := int32(1 + ring*n + i)
			next := int32(1 + ring*n + (i+1)%n)
			vertices[a] = Vertex{Position: points[i+1], Color: color}
			if ring == 0 {
				copy(indices[i*3:], []int32{0, a, next})
			} else {
				copy(indices[3*n+6*((ring-1)*n+i):], []int32{a - n, a, next, a - n, next, next - n})
			}
		}
	}
	return u.r.RenderGeometry(nil, vertices[:], indices[:])
}
