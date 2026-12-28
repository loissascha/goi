package backend

import (
	"math"
	"time"
)

type contact struct{ x, y float32 }

// Touch tracks contacts in density-independent units before UI zoom.
type Touch struct {
	points                                      map[int]contact
	start                                       contact
	pressed, last                               time.Time
	vx, vy, Base                                float32
	decay                                       float64
	stopping                                    bool
	direct, scrolling, multi, Coasting, Reduced bool
}

func (t *Touch) Reset() {
	*t = Touch{Base: t.Base, Reduced: t.Reduced}
}

func (t *Touch) Active() bool { return len(t.points) != 0 }

// ReleaseScroll lets the host take over inertia for an established drag.
// The up sample can include movement since the last batched move.
func (t *Touch) ReleaseScroll(w *Config, id int, x, y float32) bool {
	prev, held := t.points[id]
	if !held || !t.scrolling || t.multi || t.direct {
		return false
	}
	delete(t.points, id)
	t.scrolling = false
	t.ScrollBy(w, prev.x-x, prev.y-y)
	return !t.Reduced
}

// PanEnded uses UIKit's finger velocity (points/s) and UIScrollView's
// per-millisecond deceleration rate. Keep the existing touch target and zoom.
func (t *Touch) PanEnded(w *Config, id int, x, y, vx, vy float32, rate float64, now time.Time) bool {
	if !t.ReleaseScroll(w, id, x, y) {
		return false
	}
	if rate > 0 && rate < 1 && math.Hypot(float64(vx), float64(vy)) >= 50 {
		t.vx, t.vy = -vx/w.Scale, -vy/w.Scale
		t.decay = -1000 * math.Log(rate)
		t.last, t.Coasting = now, true
	}
	return true
}

// ScrollBy routes native fling deltas in dp to the original touch target.
func (t *Touch) ScrollBy(w *Config, dx, dy float32) {
	if dx != 0 || dy != 0 {
		w.Input.SetPosition(t.start.x/w.Scale, t.start.y/w.Scale)
		w.Input.Scroll(dx/w.Scale, dy/w.Scale)
	}
}

// Hold is called by the platform long-press timer. Leave non-editor holds
// alone so their context click can still be delivered on release.
func (t *Touch) Hold(w *Config) bool {
	if len(t.points) != 1 || t.multi || t.direct || t.scrolling || w.Input.PressWord == nil {
		return false
	}
	t.direct = w.Input.PressWord(t.start.x/w.Scale, t.start.y/w.Scale)
	return t.direct
}

func distance(a, b contact) float64 {
	return math.Hypot(float64(a.x-b.x), float64(a.y-b.y))
}

// Keep contacts in CSS pixels or dp: changing the UI zoom during a pinch must
// not itself generate another pinch. Defer ordinary taps until release.
func (t *Touch) Handle(w *Config, focus func(), kind string, id int, x, y float32, now time.Time) {
	in := &w.Input
	p := contact{x, y}
	prev, held := t.points[id]
	lx, ly := x/w.Scale, y/w.Scale
	if kind == "pointerdown" {
		if len(t.points) == 0 {
			stopping := t.Coasting && t.decay != 0
			t.Reset()
			t.stopping = stopping
			t.points = map[int]contact{id: p}
			t.start, t.last, t.pressed = p, now, now
			t.direct = in.DirectTouch(lx, ly)
			if t.direct {
				in.Button(lx, ly, true)
				focus()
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
		t.Reset()
		return
	}
	if kind == "pointerup" {
		delete(t.points, id)
		switch {
		case t.multi:
		case t.direct:
			in.Button(lx, ly, false)
		case t.scrolling:
			t.Coasting = !t.Reduced && now.Sub(t.last) < 80*time.Millisecond
			t.last = now
		case t.stopping:
		case distance(p, t.start) > 8:
		case now.Sub(t.pressed) > 550*time.Millisecond:
			in.ContextClick(lx, ly)
		default:
			in.Button(lx, ly, true)
			focus()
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
			// Capturing canvases receive pinches independently of app-wide zoom.
			if !in.CanvasScroll(0, float32(-180*math.Log2(b/a))) && w.PinchZoom {
				w.Scale = max(t.Base*.65, min(t.Base*3, w.Scale*float32(b/a)))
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

func (t *Touch) Inertia(w *Config, now time.Time) {
	if !t.Coasting {
		return
	}
	dt := now.Sub(t.last).Seconds()
	t.last = now
	if dt > .15 || math.Hypot(float64(t.vx), float64(t.vy)) < 12 {
		t.Coasting = false
		return
	}
	k := t.decay
	if k == 0 {
		k = 7
	}
	decay := float32(math.Exp(-k * dt))
	w.Input.SetPosition(t.start.x/w.Scale, t.start.y/w.Scale)
	dx, dy := t.vx*(1-decay)/float32(k), t.vy*(1-decay)/float32(k)
	if t.decay != 0 && w.Input.Fling != nil {
		if dx != 0 || dy != 0 {
			t.Coasting = w.Input.Fling(dx, dy)
		}
	} else {
		w.Input.Scroll(dx, dy)
	}
	t.vx *= decay
	t.vy *= decay
}
