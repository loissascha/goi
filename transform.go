package goi

import "math"

// Transform maps local points to window coordinates. Its zero value is the
// identity. Methods return a new transform and apply operations in call order.
type Transform struct {
	a, b, c, d, x, y float64
	set              bool
}

func (t Transform) matrix() Transform {
	if !t.set {
		return Transform{a: 1, d: 1, set: true}
	}
	return t
}

// Apply maps p through t.
func (t Transform) Apply(p Point) Point {
	t = t.matrix()
	x, y := float64(p.X), float64(p.Y)
	return Point{X: float32(t.a*x + t.c*y + t.x), Y: float32(t.b*x + t.d*y + t.y)}
}

// Translate adds a displacement to the result.
func (t Transform) Translate(x, y float32) Transform {
	t = t.matrix()
	t.x += float64(x)
	t.y += float64(y)
	return t
}

// Scale scales about the origin. Negative factors reflect the drawing.
func (t Transform) Scale(x, y float32) Transform {
	t = t.matrix()
	s, u := float64(x), float64(y)
	return Transform{t.a * s, t.b * u, t.c * s, t.d * u, t.x * s, t.y * u, true}
}

// Rotate rotates clockwise in radians in Goi's downward-positive Y coordinates.
func (t Transform) Rotate(radians float32) Transform {
	t = t.matrix()
	s, c := math.Sincos(float64(radians))
	return Transform{c*t.a - s*t.b, s*t.a + c*t.b, c*t.c - s*t.d, s*t.c + c*t.d, c*t.x - s*t.y, s*t.x + c*t.y, true}
}

// Inverse returns a mapping back to local coordinates, or false for singular
// or non-finite transforms.
func (t Transform) Inverse() (Transform, bool) {
	t = t.matrix()
	det := t.a*t.d - t.b*t.c
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return Transform{}, false
	}
	a, b, c, d := t.d/det, -t.b/det, -t.c/det, t.a/det
	x, y := -a*t.x-c*t.y, -b*t.x-d*t.y
	for _, v := range [...]float64{a, b, c, d, x, y} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return Transform{}, false
		}
	}
	return Transform{a, b, c, d, x, y, true}, true
}
