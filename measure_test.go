package goi

import "testing"

func TestDynamicRedraw(t *testing.T) {
	wakes := 0
	window := &windowState{onDemand: true, redraw: &redrawState{app: &App{
		wakeWindow: func() { wakes++ },
	}}}
	frame := func(width float32) {
		u := layoutRoot(300)
		u.window = window
		u.Split(Dynamic())[0].Box(BoxStyle{Width: width}, func(*UI) {})
		u.finishColumns()
	}
	frame(90)
	frame(90)
	frame(45)
	frame(45)
	if wakes != 2 {
		t.Fatalf("got %d wakes for two changes", wakes)
	}
}

func TestDynamicSplitPriority(t *testing.T) {
	window := &windowState{}
	sizes := []ColumnSize{Dynamic(), Fixed(60), Dynamic(), Flex(1), Flex(2)}
	frame := func(space float32) [5]float32 {
		u := layoutRoot(space + 4*Dark().Gap)
		u.window = window
		u.Direction = RightToLeft
		c := u.Split(sizes...)
		c[2].Box(BoxStyle{Width: 80}, func(*UI) {})
		c[0].Box(BoxStyle{ContentWidth: 40}, func(*UI) {})
		if c[0].x != u.w-c[0].Width {
			t.Fatal("first column isn't at the leading edge")
		}
		u.finishColumns()
		return [5]float32{c[0].Width, c[1].Width, c[2].Width, c[3].Width, c[4].Width}
	}
	frame(240)
	for space, want := range map[float32][5]float32{
		240: {40, 60, 80, 20, 40},
		120: {20, 60, 40, 0, 0},
		30:  {0, 30, 0, 0, 0},
		300: {40, 60, 80, 40, 80},
	} {
		if got := frame(space); got != want {
			t.Fatalf("available %v: got %v, want %v", space, got, want)
		}
	}
	if sizes[0] != Dynamic() || sizes[2] != Dynamic() {
		t.Fatal("modified caller's sizes")
	}
}

func TestDynamicVertical(t *testing.T) {
	window := &windowState{}
	frame := func() [4]float32 {
		u := layoutRoot(300)
		u.window, u.bottom = window, 240
		parts := u.SplitVertical(Dynamic(), Flex(1), Dynamic(), Dynamic())
		parts[2].Space(13)
		header := parts[0].Columns(2)
		header[1].next(10)
		header[1].next(20)
		header[0].next(18)
		u.finishColumns()
		var got [4]float32
		for i, p := range parts {
			got[i] = p.view.box.H
		}
		return got
	}
	frame()
	if got := frame(); got != [4]float32{38, 165, 13, 0} {
		t.Fatal(got)
	}
}

func TestFitContentNestedSplit(t *testing.T) {
	window := &windowState{}
	for frame := range 3 {
		u := layoutRoot(400)
		u.window = window
		u.Box(BoxStyle{FitContent: true, HorizontalAlign: AlignCenter}, func(b *UI) {
			parts := b.Split(Dynamic(), Flex(1), Flex(2))
			parts[1].Box(BoxStyle{Width: 40}, func(*UI) {})
			parts[2].Box(BoxStyle{Width: 60}, func(*UI) {})
			parts[0].Scope("left", func(c *UI) {
				c.Box(BoxStyle{Width: 32}, func(*UI) {})
			})
			if frame > 0 && (b.Width != 168 || b.x != 116 ||
				parts[0].Width != 32 || parts[1].Width != 40 || parts[2].Width != 80) {
				t.Fatalf("box %v at %v, columns %v/%v/%v", b.Width, b.x, parts[0].Width, parts[1].Width, parts[2].Width)
			}
		})
	}
}
