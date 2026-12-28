package backend

import (
	"math"
	"testing"
	"time"
)

func TestPanEnded(t *testing.T) {
	for _, step := range []time.Duration{8 * time.Millisecond, 20 * time.Millisecond} {
		var moved, anchor float32
		w := Config{Scale: 2, Input: Input{
			DirectTouch: func(float32, float32) bool { return false },
			SetPosition: func(_, y float32) { anchor = y },
			Wheel:       func(y float32) { moved += y },
			Button:      func(float32, float32, bool) { t.Fatal("stopping a fling tapped a row") },
		}}
		var touch Touch
		now := time.Unix(1, 0)
		touch.Handle(&w, nil, "pointerdown", 7, 0, 300, now)
		touch.Handle(&w, nil, "pointermove", 7, 0, 220, now)
		if !touch.PanEnded(&w, 7, 0, 200, 0, -2000, .998, now) || moved != 50 || !touch.Coasting {
			t.Fatal("lost release movement or velocity", moved)
		}
		for dt := step; dt <= time.Second; dt += step {
			touch.Inertia(&w, now.Add(dt))
		}
		want := 50 + (1-math.Pow(.998, 1000))/-math.Log(.998)
		if math.Abs(float64(moved)-want) > .01 || anchor != 150 {
			t.Fatal("unexpected pan distance or target", step, moved, anchor)
		}
		touch.Handle(&w, nil, "pointerdown", 8, 0, 100, now.Add(time.Second))
		touch.Handle(&w, nil, "pointerup", 8, 0, 100, now.Add(time.Second))
		if touch.Coasting || touch.Active() {
			t.Fatal("touch did not stop inertia")
		}
	}
}

func TestNativeFlingHandoff(t *testing.T) {
	var moved, anchor float32
	w := Config{Scale: 2, Input: Input{
		DirectTouch: func(float32, float32) bool { return false },
		SetPosition: func(_, y float32) { anchor = y },
		Wheel:       func(y float32) { moved += y },
	}}
	var touch Touch
	now := time.Unix(1, 0)
	touch.Handle(&w, nil, "pointerdown", 7, 0, 300, now)
	if touch.ReleaseScroll(&w, 7, 0, 300) || !touch.Active() {
		t.Fatal("tap should still be delivered to the widget")
	}
	touch.Handle(&w, nil, "pointermove", 7, 0, 220, now.Add(30*time.Millisecond))
	if touch.ReleaseScroll(&w, 8, 0, 210) || !touch.ReleaseScroll(&w, 7, 0, 200) {
		t.Fatal("only the scrolling contact can start a fling")
	}
	touch.Inertia(&w, now.Add(50*time.Millisecond))
	if touch.Active() || touch.Coasting || moved != 50 {
		t.Fatal("missing final movement or double inertia", moved)
	}
	anchor = 0
	touch.ScrollBy(&w, 0, 80)
	if moved != 90 || anchor != 150 {
		t.Fatal("native movement lost zoom or original target", moved, anchor)
	}
	for _, gesture := range []Touch{{multi: true}, {direct: true}, {Reduced: true}} {
		gesture.points = map[int]contact{7: {}}
		gesture.scrolling = true
		if gesture.ReleaseScroll(&w, 7, 0, 0) {
			t.Fatal("unexpected fling", gesture)
		}
	}
}

func BenchmarkPinchMove(b *testing.B) {
	b.Run("default", func(b *testing.B) { benchmarkPinchMove(b, false) })
	b.Run("enabled", func(b *testing.B) { benchmarkPinchMove(b, true) })
}

func benchmarkPinchMove(b *testing.B, enabled bool) {
	w := Config{Scale: 2, PinchZoom: enabled, Input: Input{
		DirectTouch:  func(float32, float32) bool { return false },
		SetPosition:  func(float32, float32) {},
		CanvasScroll: func(float32, float32) bool { return false },
	}}
	touch := Touch{Base: w.Scale}
	now := time.Unix(1, 0)
	touch.Handle(&w, nil, "pointerdown", 1, 40, 50, now)
	touch.Handle(&w, nil, "pointerdown", 2, 40, 100, now)
	y := float32(100)
	for b.Loop() {
		y = 250 - y
		touch.Handle(&w, nil, "pointermove", 2, 40, y, now)
	}
}

func TestTouchInertiaAndCancellation(t *testing.T) {
	var moved, anchor, canvasDelta float32
	var cancels int
	canvas := false
	w := Config{Scale: 2, Input: Input{
		DirectTouch: func(float32, float32) bool { return false },
		SetPosition: func(_, y float32) { anchor = y },
		CanvasScroll: func(_, dy float32) bool {
			canvasDelta = dy
			return canvas
		},
		Wheel:      func(y float32) { moved += y },
		CancelDrag: func() { cancels++ },
		Button:     func(float32, float32, bool) { t.Fatal("gesture produced a tap") },
	}}
	touch := Touch{Base: w.Scale}
	now := time.Unix(1, 0)
	event := func(kind string, id int, y float32) {
		now = now.Add(16 * time.Millisecond)
		touch.Handle(&w, func() { t.Fatal("gesture took focus") }, "pointer"+kind, id, 40, y, now)
	}
	for _, reduced := range []bool{false, true} {
		touch.Reduced = reduced
		moved = 0
		event("down", 1, 100)
		event("move", 1, 50)
		event("up", 1, 50)
		if moved != 25 || touch.Coasting == reduced {
			t.Fatal(moved, touch.Coasting)
		}
		touch.Inertia(&w, now.Add(10*time.Millisecond))
		if anchor != 50 || (moved > 25) == reduced {
			t.Fatal(anchor, moved)
		}
		event("down", 1, 50)
		event("down", 2, 100)
		canvas = true
		canvasDelta = 0
		event("move", 2, 150)
		if w.Scale != 2 || anchor != 50 || touch.Coasting || canvasDelta != -180 {
			t.Fatal(w.Scale, anchor, touch.Coasting, canvasDelta)
		}
		canvas = false
		event("move", 2, 100)
		if w.Scale != 2 {
			t.Fatal("pinch changed scale by default", w.Scale)
		}
		w.PinchZoom = true
		event("move", 2, 150)
		if w.Scale != 4 {
			t.Fatal(w.Scale)
		}
		w.PinchZoom = false
		event("cancel", 2, 150)
		event("up", 1, 50)
		if touch.Active() || touch.Coasting {
			t.Fatal("cancel retained gesture")
		}
		w.Scale = 2
	}
	if cancels != 2 {
		t.Fatal(cancels)
	}
}
