//go:build !sdl3

package web

import (
	"image"
	"syscall/js"
	"testing"
	"time"

	"github.com/loissascha/goi/internal/backend"
)

func TestTouchScrollAndPinch(t *testing.T) {
	w := Window{}
	w.Scale, w.touch.Base = 2, 2
	var moved float32
	w.Input = backend.Input{
		DirectTouch:  func(float32, float32) bool { return false },
		SetPosition:  func(float32, float32) {},
		Wheel:        func(y float32) { moved += y },
		CancelDrag:   func() {},
		CanvasScroll: func(float32, float32) bool { return false },
		Button:       func(float32, float32, bool) { t.Fatal("gesture produced a tap") },
	}
	now := time.Now()
	event := func(kind string, id int, y float32) {
		now = now.Add(16 * time.Millisecond)
		w.touch.Handle(&w.Config, w.focus, "pointer"+kind, id, 40, y, now)
	}
	event("down", 1, 100)
	event("move", 1, 96)
	if moved != 0 {
		t.Fatal("tap jitter scrolled")
	}
	event("move", 1, 50)
	event("up", 1, 50)
	if moved != 25 || !w.touch.Coasting {
		t.Fatal(moved, w.touch)
	}
	w.touch.Inertia(&w.Config, now.Add(16*time.Millisecond))
	if moved <= 25 {
		t.Fatal("missing inertia")
	}
	event("down", 1, 50)
	event("down", 2, 100)
	event("move", 2, 150)
	event("up", 1, 50)
	event("up", 2, 150)
	if w.touch.Coasting || w.Scale != 4 {
		t.Fatal(w.touch, w.Scale)
	}
	event("down", 1, 70)
	event("cancel", 1, 70)
	if w.touch.Active() {
		t.Fatal("canceled contact retained")
	}
}

// Run with the Go js/wasm Node test runner; no document or GPU needed.
func TestPresentDamage(t *testing.T) {
	var calls int
	var dirty image.Rectangle
	put := js.FuncOf(func(_ js.Value, a []js.Value) any {
		calls++
		x, y := a[3].Int(), a[4].Int()
		dirty = image.Rect(x, y, x+a[5].Int(), y+a[6].Int())
		return nil
	})
	defer put.Release()
	create := js.FuncOf(func(_ js.Value, a []js.Value) any {
		return map[string]any{"data": js.Global().Get("Uint8ClampedArray").New(a[0].Int() * a[1].Int() * 4)}
	})
	defer create.Release()
	w := Window{canvas: js.Global().Get("Object").New(), ctx: js.ValueOf(map[string]any{
		"createImageData": create, "putImageData": put,
	})}
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	w.present(img, image.Rectangle{})
	if calls != 1 || dirty != img.Rect {
		t.Fatal("first frame must paint the entire canvas")
	}
	data := w.pixels.Get("data")
	w.present(img, image.Rectangle{})
	if calls != 1 {
		t.Fatal("uploaded unchanged frame")
	}
	img.Pix[0] = 77
	offset := img.PixOffset(3, 4)
	img.Pix[offset] = 91
	change := image.Rect(3, 4, 5, 5)
	w.present(img, change)
	if calls != 2 || dirty != change || data.Index(0).Int() != 0 || data.Index(offset).Int() != 91 {
		t.Fatal("expected only the changed band copied into the retained buffer")
	}
	img = image.NewRGBA(image.Rect(0, 0, 4, 9))
	w.present(img, image.Rectangle{})
	if calls != 3 || dirty != img.Rect || w.pixels.Get("data").Equal(data) || w.canvas.Get("height").Int() != 9 {
		t.Fatal("resize must replace the backing store")
	}
}

func TestLogicalPointerAndWheel(t *testing.T) {
	rect := js.FuncOf(func(js.Value, []js.Value) any {
		return map[string]any{"left": 42, "top": 11}
	})
	defer rect.Release()
	prevented := false
	prevent := js.FuncOf(func(js.Value, []js.Value) any { prevented = true; return nil })
	defer prevent.Release()
	w := Window{canvas: js.ValueOf(map[string]any{"getBoundingClientRect": rect})}
	w.Scale = 2
	var x, y, dy float32
	w.Input = backend.Input{
		Motion:      func(a, b float32) { x, y = a, b },
		SetPosition: func(a, b float32) { x, y = a, b },
		Wheel:       func(d float32) { dy = d },
		LineHeight:  30,
	}
	e := js.ValueOf(map[string]any{
		"type": "pointermove", "isPrimary": true, "clientX": 84, "clientY": 51,
		"ctrlKey": false, "metaKey": false, "altKey": false, "shiftKey": false,
		"deltaMode": 0, "deltaX": 0, "deltaY": 4, "preventDefault": prevent,
	})
	w.pointer(e)
	if x != 21 || y != 20 {
		t.Fatalf("logical point = %v,%v", x, y)
	}
	e.Set("type", "wheel")
	w.pointer(e)
	if !prevented || dy != 2 {
		t.Fatalf("pixel wheel = %v, prevented = %t", dy, prevented)
	}
	e.Set("deltaMode", 1)
	w.pointer(e)
	if dy != 120 {
		t.Fatalf("line wheel = %v", dy)
	}
	var stepped bool
	w.Input.WheelSteps = func(_, y float32) { dy, stepped = y, true }
	e.Set("deltaMode", 0)
	for _, tc := range []struct {
		pixels, legacy float64
		step           bool
	}{
		{100, -120, true}, {-200, 240, true}, {120, 0, true},
		{2.25, -6, false}, {100, -300, false}, {60.5, -120, false},
	} {
		e.Set("deltaY", tc.pixels)
		e.Set("wheelDeltaY", tc.legacy)
		stepped = false
		w.pointer(e)
		if stepped != tc.step || dy != float32(tc.pixels)/2 {
			t.Fatalf("pixel wheel %+v: stepped=%v distance=%v", tc, stepped, dy)
		}
	}
	e.Set("deltaY", 100)
	e.Set("wheelDeltaY", -120)
	e.Set("deltaX", 3)
	w.pointer(e)
	if stepped {
		t.Fatal("smoothed diagonal trackpad input")
	}
	e.Set("deltaX", 0)
	w.touch.Reduced = true
	w.pointer(e)
	if stepped || dy != 50 {
		t.Fatal("reduced motion should preserve the direct pixel distance")
	}
}
