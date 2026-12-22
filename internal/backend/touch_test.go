package backend

import (
	"testing"
	"time"
)

func TestTouchInertiaAndCancellation(t *testing.T) {
	var moved, anchor float32
	var cancels int
	canvas := false
	w := Config{Scale: 2, Input: Input{
		DirectTouch:  func(float32, float32) bool { return false },
		SetPosition:  func(_, y float32) { anchor = y },
		CanvasScroll: func(float32, float32) bool { return canvas },
		Wheel:        func(y float32) { moved += y },
		CancelDrag:   func() { cancels++ },
		Button:       func(float32, float32, bool) { t.Fatal("gesture produced a tap") },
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
		event("move", 2, 150)
		if w.Scale != 2 || anchor != 50 || touch.Coasting {
			t.Fatal(w.Scale, anchor, touch.Coasting)
		}
		canvas = false
		event("move", 2, 250)
		if w.Scale != 4 {
			t.Fatal(w.Scale)
		}
		event("cancel", 2, 250)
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
