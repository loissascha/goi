// Command vector edits a shooting star's cubic Bézier trail in model space.
package main

import (
	"flag"
	"fmt"
	"log"
	"math"

	"github.com/loissascha/goi"
)

func main() {
	renderer := flag.String("renderer", "", "renderer (software, gles or metal)")
	flag.Parse()
	e := initial()
	if err := goi.Run(goi.Options{
		Title: "Shooting star • Goi vector paths", Renderer: *renderer, OnDemand: true,
		Width: 960, Height: 660, MinWidth: 420, MinHeight: 360,
	}, e.frame); err != nil {
		log.Fatal(err)
	}
}

func pt(x, y float32) goi.Point { return goi.Point{X: x, Y: y} }

func rgb(r, g, b uint8) goi.Color { return goi.Color{R: r, G: g, B: b, A: 255} }

var (
	night = rgb(16, 23, 53)
	cream = rgb(255, 246, 204)
	gold  = rgb(255, 193, 72)
	mint  = rgb(83, 224, 206)
	coral = rgb(255, 107, 114)
)

type editor struct {
	points      [4]goi.Point
	angle, zoom float32
	guides      bool
	drag        int
	offset      goi.Point
}

func initial() editor {
	return editor{
		points: [4]goi.Point{pt(-245, 82), pt(-108, -169), pt(-30, 147), pt(166, -62)},
		zoom:   1, guides: true, drag: -1,
	}
}

func (e *editor) frame(u *goi.UI) {
	header := u.Split(goi.Flex(1), goi.Fixed(98), goi.Fixed(80))
	header[0].Label("Shooting star", u.HeadingStyle())
	header[1].Checkbox("guides", "Guides", &e.guides)
	if header[2].Button("reset", "Reset") {
		*e = initial()
	}
	controls := u.Split(goi.Fixed(56), goi.Flex(1), goi.Fixed(44), goi.Flex(1))
	controls[0].Label("Rotate")
	controls[1].Slider("rotation", &e.angle, -180, 180, goi.SliderOptions{
		ShowValue: true, Step: 1, Bipolar: true,
		Format: func(v float32) string { return fmt.Sprintf("%.0f°", v) },
	})
	controls[2].Label("Zoom")
	controls[3].Slider("zoom", &e.zoom, .5, 2, goi.SliderOptions{
		ShowValue: true,
		Format:    func(v float32) string { return fmt.Sprintf("%.0f%%", v*100) },
	})
	hint := "Drag squares to move anchors or circles to bend the trail."
	if !e.guides {
		hint = "Turn on Guides to edit the Bézier curve."
	}
	u.Label(hint, goi.LabelStyle{Text: u.Theme.Muted, Wrap: true})
	u.InteractiveCanvas("sky", u.AvailableHeight(), func(_ *goi.Renderer, b goi.Rect, p goi.Pointer) error {
		scale := min(b.W/600, b.H/390) * e.zoom
		view := goi.Transform{}.Scale(scale, scale).Rotate(e.angle*math.Pi/180).
			Translate(b.X+b.W/2, b.Y+b.H/2)
		if err := u.DrawRect(b, night, 10); err != nil {
			return err
		}
		inverse, ok := view.Inverse()
		if !ok {
			return nil
		}
		hot := e.input(p, b, inverse, scale)
		if err := e.artwork(u, view, scale); err != nil {
			return err
		}
		if e.guides {
			return e.overlay(u, view, hot)
		}
		return nil
	}, goi.CanvasOptions{Cursor: goi.CursorCrosshair, Samples: true})
}

func (e *editor) input(p goi.Pointer, b goi.Rect, inverse goi.Transform, scale float32) int {
	if !e.guides || p.Cancelled {
		e.drag = -1
		return -1
	}
	// Canvas samples are local; the inverse expects window coordinates.
	local := func(x, y float32) goi.Point {
		return inverse.Apply(pt(b.X+x, b.Y+y))
	}
	hit := func(q goi.Point) int {
		best, radius := -1, 12/scale
		limit := radius * radius
		for i, a := range e.points {
			dx, dy := a.X-q.X, a.Y-q.Y
			if d := dx*dx + dy*dy; d <= limit {
				best, limit = i, d
			}
		}
		return best
	}
	for _, s := range p.Samples() {
		q := local(s.X, s.Y)
		if s.Kind == goi.PointerPress && s.Button == goi.LeftButton {
			e.drag = hit(q)
			if e.drag >= 0 {
				a := e.points[e.drag]
				e.offset = pt(a.X-q.X, a.Y-q.Y)
			}
		}
		release := s.Kind == goi.PointerRelease && s.Button == goi.LeftButton
		if e.drag >= 0 && (s.Kind == goi.PointerMove || release) {
			e.points[e.drag] = pt(q.X+e.offset.X, q.Y+e.offset.Y)
		}
		if release {
			e.drag = -1
		}
	}
	if !p.Held {
		e.drag = -1
	}
	if e.drag >= 0 || !p.Hovered {
		return e.drag
	}
	return hit(local(p.X, p.Y))
}

func (e *editor) artwork(u *goi.UI, view goi.Transform, scale float32) error {
	var path goi.Path
	// Four inward curves form each glint.
	for _, s := range []struct{ x, y, r float32 }{
		{-236, -96, 14}, {-172, -127, 5}, {-53, 114, 10}, {48, -104, 8},
		{205, 87, 17}, {142, 128, 5}, {253, -145, 7}, {-135, 85, 4},
	} {
		x, y, r := s.x, s.y, s.r
		path.Reset()
		path.MoveTo(pt(x, y-r))
		path.QuadTo(pt(x, y), pt(x+r*.7, y))
		path.QuadTo(pt(x, y), pt(x, y+r))
		path.QuadTo(pt(x, y), pt(x-r*.7, y))
		path.QuadTo(pt(x, y), pt(x, y-r))
		path.Close()
		if err := u.FillPath(&path, cream, view); err != nil {
			return err
		}
	}

	// Fan out the three strokes at the tail and converge at the star.
	a, b, c, d := e.points[0], e.points[1], e.points[2], e.points[3]
	for _, band := range []struct {
		dy, width float32
		ink       goi.Color
	}{{-29, 11, coral}, {29, 11, mint}, {0, 17, gold}} {
		dy := band.dy
		path.Reset()
		path.MoveTo(pt(a.X, a.Y+dy))
		path.CubicTo(pt(b.X, b.Y+dy), pt(c.X, c.Y+dy), d)
		if err := u.StrokePath(&path, band.ink, band.width*scale, view); err != nil {
			return err
		}
	}

	// Alternating outer and inner vertices give a simple concave contour.
	path.Reset()
	for i := range 10 {
		y, x := math.Sincos(float64(i)*math.Pi/5 - 1.33)
		r := float32(75)
		if i%2 == 1 {
			r = 36
		}
		q := pt(d.X+r*float32(x), d.Y+r*float32(y))
		if i == 0 {
			path.MoveTo(q)
		} else {
			path.LineTo(q)
		}
	}
	path.Close()
	if err := u.FillPath(&path, gold, view); err != nil {
		return err
	}
	return u.StrokePath(&path, cream, 5*scale, view)
}

func (e *editor) overlay(u *goi.UI, view goi.Transform, hot int) error {
	// Transform centers only so the handles stay easy to grab at any zoom.
	var line goi.Path
	for _, i := range []int{0, 2} {
		line.Reset()
		line.MoveTo(e.points[i])
		line.LineTo(e.points[i+1])
		if err := u.StrokePath(&line, cream, 1.5, view); err != nil {
			return err
		}
	}
	for i, q := range e.points {
		center := view.Apply(q)
		mark := func(r float32, ink goi.Color) error {
			if i == 1 || i == 2 {
				return u.DrawCircle(center, r, ink)
			}
			return u.DrawRect(goi.Rect{X: center.X - r, Y: center.Y - r, W: 2 * r, H: 2 * r}, ink, 2)
		}
		ink := cream
		if i == hot {
			ink = mint
			if err := mark(11, mint); err != nil {
				return err
			}
		}
		if err := mark(8, night); err != nil {
			return err
		}
		if err := mark(5.5, ink); err != nil {
			return err
		}
	}
	return nil
}
