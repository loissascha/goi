// Command envelope demonstrates a draggable custom control and grouped edits.
package main

import (
	"context"
	"fmt"
	"log"
	"math"

	"github.com/loissascha/goi"
)

type envelope struct {
	Attack, Decay, Sustain, Release float32
}

func (e envelope) points(w, h float32) [5]goi.Point {
	// One second of hold time keeps the middle segment visible.
	scale := (w - 20) / (1 + e.Attack + e.Decay + e.Release)
	y := h - 10 - e.Sustain*(h-20)
	return [5]goi.Point{{X: 10, Y: h - 10}, {X: 10 + e.Attack*scale, Y: 10},
		{X: 10 + (e.Attack+e.Decay)*scale, Y: y}, {X: w - 10 - e.Release*scale, Y: y}, {X: w - 10, Y: h - 10}}
}

type gesture struct {
	handle            int
	start             envelope
	x, secondsPerUnit float32
}

func (g *gesture) widget(u *goi.UI, e *envelope, commit func(envelope)) {
	cursor := goi.CursorCrosshair
	if g.handle != 0 {
		cursor = goi.CursorGrabbing
	}
	s := u.Widget("curve", 185, func(c goi.WidgetContext) error {
		b := c.Bounds
		points := e.points(b.W, b.H)
		for j := range points {
			points[j].X += b.X
			points[j].Y += b.Y
			if j > 0 {
				if err := c.UI.DrawLine(points[j-1], points[j], c.Theme.Accent, 2); err != nil {
					return err
				}
			}
			if j > 0 && j < 4 {
				if err := c.UI.DrawCircle(points[j], 7, c.Theme.Text); err != nil {
					return err
				}
			}
		}
		return nil
	}, goi.CanvasOptions{Samples: true, Cursor: cursor})
	w, h := s.Bounds.W, s.Bounds.H
	for _, p := range s.Pointer.Samples() {
		switch p.Kind {
		case goi.PointerPress:
			if p.Button != goi.LeftButton {
				continue
			}
			for j, pt := range e.points(w, h) {
				if j > 0 && j < 4 && math.Hypot(float64(p.X-pt.X), float64(p.Y-pt.Y)) < 14 {
					*g = gesture{j, *e, p.X, (1 + e.Attack + e.Decay + e.Release) / max(1, w-20)}
					break
				}
			}
		case goi.PointerCancel:
			if g.handle != 0 {
				*e = g.start
				g.handle = 0
			}
		case goi.PointerMove, goi.PointerRelease:
			if g.handle == 0 || p.Kind == goi.PointerRelease && p.Button != goi.LeftButton {
				continue
			}
			delta := (p.X - g.x) * g.secondsPerUnit
			switch g.handle {
			case 1:
				e.Attack = min(120, max(0, g.start.Attack+delta))
			case 2:
				e.Decay = min(120, max(0, g.start.Decay+delta))
			case 3:
				e.Release = min(120, max(0, g.start.Release-delta))
			}
			if g.handle != 1 {
				e.Sustain = min(1, max(0, (h-10-p.Y)/(h-20)))
			}
			if p.Kind == goi.PointerRelease {
				commit(g.start)
				g.handle = 0
			}
		}
	}
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var save exporter
	e := envelope{.2, .35, .6, .5}
	var drag gesture
	var history []envelope
	starts := make(map[string]envelope)
	commit := func(old envelope) {
		if e != old {
			history = append(history, old)
		}
	}
	err := goi.Run(goi.Options{Title: "Envelope", Width: 640, Height: 650, MinWidth: 400, MinHeight: 400}, func(u *goi.UI) {
		u.Label("Drag the handles. Right-click the release slider to reset.")
		u.ScrollArea("settings", max(180, u.Height-210), nil, func(body *goi.UI) {
			drag.widget(body, &e, commit)
			group := func(id string, before envelope) {
				s := body.State(id)
				if s.EditStarted {
					starts[id] = before
				}
				if s.EditCommitted {
					commit(starts[id])
				}
			}
			for _, f := range []struct {
				name  string
				value *float32
				high  float32
				unit  string
			}{
				{"Attack", &e.Attack, 120, "s"}, {"Decay", &e.Decay, 120, "s"}, {"Sustain", &e.Sustain, 1, ""}, {"Release", &e.Release, 120, "s"},
			} {
				before := e
				body.FloatField(f.name, f.value, 0, f.high, goi.FloatFieldOptions{Prefix: f.name, Suffix: f.unit, Step: .01, Precision: 3})
				group(f.name, before)
			}
			before := e
			v := float32(math.Log1p(float64(e.Release)))
			if body.Slider("scale", &v, 0, float32(math.Log1p(120)), goi.SliderOptions{Step: .01, ShowValue: true, Format: func(x float32) string { return fmt.Sprintf("%.2f s", math.Expm1(float64(x))) }}) {
				e.Release = min(120, float32(math.Expm1(float64(v))))
			}
			group("scale", before)
			if body.State("scale").RightClicked {
				e.Release = .5
				commit(before)
			}
		})
		if u.Button("undo", "Undo") || u.Shortcut(goi.ModShortcut, 'Z') {
			if n := len(history); n > 0 {
				e = history[n-1]
				history = history[:n-1]
			}
		}
		save.frame(ctx, u, e)
	})
	cancel()
	save.work.Wait()
	if err != nil {
		log.Fatal(err)
	}
}
