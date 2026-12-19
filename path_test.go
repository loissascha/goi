//go:build !sdl3

package goi

import (
	"image"
	"math"
	"testing"

	"github.com/loissascha/goi/internal/render/software"
)

func TestTransformOrder(t *testing.T) {
	p := Point{X: 2, Y: 3}
	m := Transform{}.Scale(-2, 3).Rotate(math.Pi/2).Translate(20, 30)
	if got := m.Apply(p); got != (Point{X: 11, Y: 26}) {
		t.Fatal(got)
	}
	back, ok := m.Inverse()
	q := back.Apply(m.Apply(p))
	if !ok || math.Hypot(float64(q.X-p.X), float64(q.Y-p.Y)) > 1e-5 {
		t.Fatal(q)
	}
	for _, bad := range []Transform{m.Scale(0, 1), m.Rotate(float32(math.NaN()))} {
		if _, ok := bad.Inverse(); ok {
			t.Fatal("invalid inverse")
		}
	}
}

func pathScene(u *UI) {
	u.BackgroundCanvas(func(_ *Renderer, _ Rect) error {
		var p Path
		p.MoveTo(Point{})
		p.LineTo(Point{X: 64})
		p.LineTo(Point{X: 64, Y: 64})
		p.LineTo(Point{X: 32, Y: 40})
		p.LineTo(Point{Y: 64})
		p.Close()
		p.MoveTo(Point{X: 12, Y: 12})
		p.LineTo(Point{X: 12, Y: 28})
		p.LineTo(Point{X: 28, Y: 28})
		p.LineTo(Point{X: 28, Y: 12})
		if err := u.FillPath(&p, Color{R: 255, A: 255}, Transform{}.Translate(8, 8)); err != nil {
			return err
		}
		p.Reset()
		p.MoveTo(Point{X: 12, Y: 84})
		p.QuadTo(Point{X: 24, Y: 60}, Point{X: 36, Y: 84})
		p.CubicTo(Point{X: 44, Y: 96}, Point{X: 52, Y: 60}, Point{X: 68, Y: 84})
		return u.StrokePath(&p, Color{G: 255, A: 160}, 8)
	})
}

func TestPathPixels(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 2} {
		cache, err := newTextCache(nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(cache.close)
		s := windowState{cache: cache, theme: Dark(), frame: pathScene}
		r := &Renderer{}
		r.commands.ResetAtlas()
		r.commands.Begin(int(80*scale), int(100*scale), scale)
		if _, _, err := s.draw(r, 80, 100, scale); err != nil {
			t.Fatal(err)
		}
		f := &r.commands.Frame
		software.Rasterize(f)
		at := func(x, y int) Color {
			p := f.Pixels.RGBAAt(int(float32(x)*scale), int(float32(y)*scale))
			return Color(p)
		}
		if at(12, 12).R != 255 || at(24, 24) != at(0, 0) || at(40, 60) != at(0, 0) {
			t.Fatal(scale, "fill, winding or notch", at(12, 12), at(24, 24), at(40, 60))
		}
		if at(10, 84).G < 150 || at(24, 72).G < 150 || at(6, 84) != at(0, 0) {
			t.Fatal(scale, "caps or curve", at(10, 84), at(24, 72))
		}
		fringe := false
		for i, a := range cache.paths[1].image.src.(*image.NRGBA).Pix {
			if i%4 == 3 && a > 0 && a < 160 {
				fringe = true
				break
			}
		}
		if !fringe {
			t.Fatal("missing antialiasing")
		}
	}
}

func TestPathCacheAndClip(t *testing.T) {
	show := true
	x := float32(20)
	s, draw := widgetFrames(t, func(u *UI) {
		if !show {
			return
		}
		u.Canvas(40, func(_ *Renderer, b Rect) error {
			var p Path
			p.MoveTo(Point{X: -500, Y: -500})
			p.LineTo(Point{X: x, Y: 1000})
			p.LineTo(Point{X: 1000, Y: -500})
			return u.FillPath(&p, Color{A: 255})
		})
	})
	r := s.cache.paths[0]
	if r.bounds.Dy() != 40 || r.bounds.Dx() > 400 {
		t.Fatal(r.bounds)
	}
	v := r.image.version
	draw()
	if r.image.version != v {
		t.Fatal("rebuilt unchanged path")
	}
	x++
	draw()
	if r.image.version == v {
		t.Fatal("missed point change")
	}
	show = false
	draw()
	if len(s.cache.paths)+len(s.cache.images) != 0 {
		t.Fatal("retained hidden path")
	}
}
