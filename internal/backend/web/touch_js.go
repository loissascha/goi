//go:build !sdl3 && !gogpu

package web

import (
	"math"
	"time"
)

type contact struct{ x, y float32 }
type touchState struct {
	points                                      map[int]contact
	start                                       contact
	pressed, last                               time.Time
	vx, vy, base                                float32
	direct, scrolling, multi, coasting, reduced bool
}

func (t *touchState) reset() {
	*t = touchState{base: t.base, reduced: t.reduced}
}

func distance(a, b contact) float64 {
	return math.Hypot(float64(a.x-b.x), float64(a.y-b.y))
}

// Keep contacts in CSS pixels: changing the UI zoom during a pinch must
// not itself generate another pinch. Defer ordinary taps until release.
func (w *Window) handleTouch(kind string, id int, x, y float32, now time.Time) {
	t, in := &w.touch, &w.Input
	p := contact{x, y}
	prev, held := t.points[id]
	lx, ly := x/w.Scale, y/w.Scale
	if kind == "pointerdown" {
		if len(t.points) == 0 {
			t.reset()
			t.points = map[int]contact{id: p}
			t.start, t.last, t.pressed = p, now, now
			t.direct = in.DirectTouch(lx, ly)
			if t.direct {
				in.Button(lx, ly, true)
				w.focus()
			}
		} else {
			if t.direct {
				in.CancelDrag()
				t.direct = false
			}
			t.multi = true
			t.points[id] = p
		}
		return
	}
	if !held {
		return
	}
	if kind == "pointercancel" {
		in.CancelDrag()
		t.reset()
		return
	}
	if kind == "pointerup" {
		delete(t.points, id)
		switch {
		case t.multi:
		case t.direct:
			in.Button(lx, ly, false)
		case t.scrolling:
			t.coasting = !t.reduced && now.Sub(t.last) < 80*time.Millisecond
			t.last = now
		case distance(p, t.start) > 8:
		case now.Sub(t.pressed) > 550*time.Millisecond:
			in.ContextClick(lx, ly)
		default:
			in.Button(lx, ly, true)
			w.focus()
			in.Button(lx, ly, false)
		}
		return
	}
	t.points[id] = p
	if t.multi {
		if len(t.points) != 2 {
			return
		}
		for other, q := range t.points {
			if other == id {
				continue
			}
			a, b := distance(prev, q), distance(p, q)
			if min(a, b) < 8 {
				return
			}
			in.SetPosition((x+q.x)/(2*w.Scale), (y+q.y)/(2*w.Scale))
			if !in.CanvasScroll(0, float32(-180*math.Log2(b/a))) {
				w.Scale = max(t.base*.65, min(t.base*3, w.Scale*float32(b/a)))
			}
		}
		return
	}
	if t.direct {
		in.Motion(lx, ly)
		return
	}
	if !t.scrolling {
		if distance(p, t.start) < 8 {
			return
		}
		t.scrolling = true
		prev = t.start
	}
	in.SetPosition(t.start.x/w.Scale, t.start.y/w.Scale)
	dx, dy := (prev.x-x)/w.Scale, (prev.y-y)/w.Scale
	in.Scroll(dx, dy)
	dt := float32(max(.008, now.Sub(t.last).Seconds()))
	t.vx, t.vy = .4*t.vx+.6*dx/dt, .4*t.vy+.6*dy/dt
	t.last = now
}

func (w *Window) inertia(now time.Time) {
	t := &w.touch
	if !t.coasting {
		return
	}
	dt := now.Sub(t.last).Seconds()
	t.last = now
	if dt > .15 || math.Hypot(float64(t.vx), float64(t.vy)) < 12 {
		t.coasting = false
		return
	}
	decay := float32(math.Exp(-7 * dt))
	w.Input.SetPosition(t.start.x/w.Scale, t.start.y/w.Scale)
	w.Input.Scroll(t.vx*(1-decay)/7, t.vy*(1-decay)/7)
	t.vx *= decay
	t.vy *= decay
}
