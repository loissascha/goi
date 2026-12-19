//go:build !sdl3

package goi

import (
	"math"
	"testing"
)

func TestSliderScales(t *testing.T) {
	for _, scale := range []SliderScale{SliderLinear, SliderLogarithmic, SliderQuadratic} {
		a := sliderAxis{low: 1, high: 10000, scale: scale}
		for j := 0; j <= 100; j++ {
			x := float32(j) / 100
			if absSlider(a.position(a.value(x))-x) > .00001 {
				t.Fatalf("scale %d, position %v", scale, x)
			}
		}
	}
}

func TestVerticalSliderInput(t *testing.T) {
	v, reset := float32(1), float32(25)
	var state WidgetState
	s, draw := widgetFrames(t, func(u *UI) {
		u.Slider("v", &v, 1, 10000, SliderOptions{Vertical: true, Scale: SliderLogarithmic, Height: 220, DefaultValue: &reset})
		state = u.State("v")
	})
	s.button(50, 130, true)
	draw()
	if v != 100 || !state.EditStarted || s.cursor() != CursorResizeVertical {
		t.Fatal(v, state)
	}
	s.motion(50, 15)
	draw()
	if v != 10000 {
		t.Fatal(v)
	}
	s.escape()
	draw()
	if !state.EditCanceled || v != 1 {
		t.Fatal(v, state)
	}
	for range 2 {
		s.button(50, 130, true)
		s.button(50, 130, false)
		draw()
	}
	if v != reset || !state.EditCommitted {
		t.Fatal(v, state)
	}
	s.send("v", action{key: keyUp})
	draw()
	if v <= reset {
		t.Fatal(v)
	}
}

func TestSliderPrecisionSnapAndEntry(t *testing.T) {
	v := float32(50)
	var state WidgetState
	editable := false
	s, draw := widgetFrames(t, func(u *UI) {
		u.Slider("v", &v, 0, 100, SliderOptions{SnapPoints: []float32{25}, Editable: editable})
		state = u.State("v")
	})
	s.mods = ModShift
	s.button(200, 40, true)
	s.motion(370, 40)
	draw()
	s.mods = 0
	s.button(370, 40, false)
	draw()
	if v != 55 || !state.EditCommitted {
		t.Fatal(v, state)
	}
	s.button(118, 40, true)
	s.button(118, 40, false)
	draw()
	if v != 25 {
		t.Fatal(v)
	}
	editable = true
	draw()
	s.focus = "v/value"
	s.send(s.focus, action{key: keySelectAll})
	s.send(s.focus, action{text: "3.75"})
	draw()
	if v != 3.75 || !state.EditStarted || !state.Changed {
		t.Fatal(v, state)
	}
	s.escape()
	draw()
	if v != 25 || !state.EditCanceled {
		t.Fatal(v, state)
	}
}

func TestRangeSliderHandles(t *testing.T) {
	a, b := float32(25), float32(75)
	var state WidgetState
	s, draw := widgetFrames(t, func(u *UI) {
		u.RangeSlider("r", &a, &b, 0, 100, SliderOptions{Step: 5})
		state = u.State("r")
	})
	s.focus = "r"
	s.send("r", action{key: keySpace})
	s.send("r", action{key: keyLeft})
	draw()
	if a != 25 || b != 70 || !state.EditCommitted {
		t.Fatal(a, b, state)
	}
	s.button(115, 38, true)
	s.motion(500, 38)
	draw()
	if a != 70 || b != 70 {
		t.Fatal(a, b)
	}
	s.escape()
	draw()
	if a != 25 || b != 70 || !state.EditCanceled {
		t.Fatal(a, b, state)
	}
	a, b = 50, 50
	draw()
	s.button(200, 38, true)
	s.button(370, 38, false)
	draw()
	if a != 50 || b != 100 {
		t.Fatal(a, b)
	}
	s.button(360, 38, true)
	s.button(10, 38, false)
	draw()
	if a != 50 || b != 50 {
		t.Fatal(a, b)
	}
}

func TestRangeSliderEditableBounds(t *testing.T) {
	lo, hi := float32(20), float32(70)
	var state WidgetState
	s, draw := widgetFrames(t, func(u *UI) {
		u.RangeSlider("band", &lo, &hi, 0, 100, SliderOptions{Editable: true})
		state = u.State("band")
	})
	s.focus = "band/upper"
	s.send(s.focus, action{key: keySelectAll})
	s.send(s.focus, action{text: "10"})
	draw()
	if hi != lo || !state.EditStarted {
		t.Fatal(lo, hi, state)
	}
	s.escape()
	draw()
	if hi != 70 || !state.EditCanceled {
		t.Fatal(lo, hi, state)
	}
	s.focus = "band"
	s.keyState(1, KeySpace, true, false)
	if len(s.shortcuts) != 0 {
		t.Fatal("range handle shortcut leaked")
	}
}

func TestNumericDragAndDraft(t *testing.T) {
	n, x := math.MaxInt-10, float32(2)
	var ns, xs WidgetState
	s, draw := widgetFrames(t, func(u *UI) {
		u.NumberField("n", &n, math.MinInt, math.MaxInt, NumberFieldOptions{DragSpeed: 1})
		u.FloatField("x", &x, 0, 100, FloatFieldOptions{DragSpeed: .5})
		ns, xs = u.State("n"), u.State("x")
	})
	s.button(30, 40, true)
	s.motion(35, 40)
	draw()
	if n != math.MaxInt-5 || !ns.EditStarted {
		t.Fatal(n, ns)
	}
	s.motion(100, 40)
	draw()
	if n != math.MaxInt || ns.EditCommitted {
		t.Fatal(n, ns)
	}
	s.escape()
	draw()
	if !ns.EditCanceled || n != math.MaxInt-10 {
		t.Fatal(n, ns)
	}
	s.mods = ModShift
	s.button(30, 80, true)
	s.button(50, 80, false)
	draw()
	if x != 3 || !xs.EditStarted || !xs.EditCommitted {
		t.Fatal(x, xs)
	}
	s.mods = 0
	s.button(90, 80, true)
	s.button(90, 80, false)
	draw()
	if s.focus != "x" {
		t.Fatal(s.focus)
	}
	s.send("x", action{key: keySelectAll})
	s.send("x", action{text: "1.25"})
	draw()
	if x != 1.25 || !xs.EditStarted {
		t.Fatal(x, xs)
	}
	s.escape()
	draw()
	if x != 3 || !xs.EditCanceled {
		t.Fatal(x, xs)
	}
}

func TestStackedSplitter(t *testing.T) {
	f := float32(.5)
	var h [2]float32
	s, draw := widgetFrames(t, func(u *UI) {
		p := u.Splitter("split", &f, 226, SplitterOptions{Stacked: true, MinTop: 40, MinBottom: 50, Collapsible: true, ResetFraction: .6})
		for j := range p {
			h[j] = p[j].AvailableHeight()
		}
		p[0].Button("top", "Top")
		p[1].Button("bottom", "Bottom")
		u.Button("after", "After")
	})
	if h != [2]float32{100, 100} || s.hit(40, 133) != "split" || s.hit(40, 255) != "after" {
		t.Fatal(h, s.targets)
	}
	s.button(40, 133, true)
	s.motion(40, 205)
	draw()
	if f != .75 || h[1] != 50 {
		t.Fatal(f, h)
	}
	s.escape()
	draw()
	if f != .5 {
		t.Fatal(f)
	}
	s.send("split", action{key: keyHome})
	draw()
	if h[0] != 0 || s.hit(40, 40) == "top" {
		t.Fatal(h)
	}
	s.send("split", action{key: keyEnter})
	draw()
	if f != .6 {
		t.Fatal(f)
	}
}

func TestScrollArea2D(t *testing.T) {
	var state ScrollState
	var clicks int
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea2D("view", 130, 800, &state, func(body *UI) {
			body.Button("first", "First")
			body.Space(180)
			parts := body.Split(Flex(1), Fixed(60))
			if parts[1].Button("last", "Last") {
				clicks++
			}
		})
	})
	draw()
	if state.Visible.W != 348 || state.Visible.H != 118 || state.ContentHeight != 264 {
		t.Fatal(state)
	}
	s.motion(70, 50)
	in := s.backendInput()
	in.Scroll(30, 40)
	draw()
	if state.Offset != (Point{X: 30, Y: 40}) {
		t.Fatal(state)
	}
	s.mods = ModShift
	s.wheel(50)
	s.mods = 0
	draw()
	if state.Offset != (Point{X: 80, Y: 40}) {
		t.Fatal(state)
	}
	s.focus = "first"
	s.tab(false, 300)
	draw()
	if s.focus != "last" || state.Offset != (Point{X: 452, Y: 146}) || s.hit(355, 125) != "last" {
		t.Fatal(s.focus, state, s.targets)
	}
	s.button(355, 125, true)
	s.button(355, 125, false)
	draw()
	if clicks != 1 {
		t.Fatal(clicks)
	}
	state.Reveal = &Rect{W: 10, H: 10}
	draw()
	if state.Offset != (Point{}) || state.Reveal != nil {
		t.Fatal(state)
	}
	s.button(25, 145, true)
	s.button(600, 145, false)
	draw()
	if state.Offset.X != 452 || state.Offset.Y != 0 {
		t.Fatal(state)
	}
}

func TestScrollArea2DResizeAndNestedWheel(t *testing.T) {
	width := float32(500)
	var state ScrollState
	var captured bool
	var dx, dy float32
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea2D("view", 130, width, &state, func(body *UI) {
			body.Widget("tool", 100, func(c WidgetContext) error {
				dx, dy = c.Pointer.WheelX, c.Pointer.WheelY
				return nil
			}, CanvasOptions{CaptureWheel: captured})
			body.Space(33)
		})
	})
	if state.Visible.W != 348 || state.Visible.H != 118 {
		t.Fatal(state)
	}
	s.motion(60, 40)
	captured = true
	draw()
	in := s.backendInput()
	in.Scroll(10, 20)
	draw()
	if dx != 10 || dy != 20 || state.Offset != (Point{}) {
		t.Fatal(dx, dy, state)
	}
	captured = false
	draw()
	in.Scroll(500, 500)
	draw()
	draw()
	if state.Offset != (Point{X: 152, Y: 15}) {
		t.Fatal(state)
	}
	width = 350
	draw()
	if state.Offset.X != 2 {
		t.Fatal(state)
	}
	width = 300
	draw()
	if state.Offset != (Point{X: 0, Y: 3}) || state.Visible.H != 130 {
		t.Fatal(state)
	}
}
