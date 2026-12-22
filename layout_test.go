package goi

import (
	"strings"
	"testing"
)

func layoutRoot(width float32) *UI {
	return &UI{Theme: Dark(), Width: width, w: width, input: &input{}, frameState: &frameState{
		seen: make(map[string]bool),
	}}
}

func TestBoxAlignment(t *testing.T) {
	for align, x := range map[TextAlign]float32{AlignLeft: 0, AlignCenter: 60, AlignRight: 120} {
		for vertical, y := range map[VerticalAlign]float32{AlignTop: 0, AlignMiddle: 40, AlignBottom: 80} {
			u := layoutRoot(300)
			u.Box(BoxStyle{Width: 200, Height: 100, ContentWidth: 80, ContentHeight: 20,
				HorizontalAlign: align, VerticalAlign: vertical}, func(b *UI) {
				if got := b.next(20); got != (Rect{X: x, Y: y, W: 80, H: 20}) {
					t.Fatalf("alignment %d,%d: %+v", align, vertical, got)
				}
			})
			if got := u.next(10); got.Y != 100+u.Theme.Gap || got.W != 300 {
				t.Fatal(got)
			}
		}
	}
}

func TestBoxFitAndClip(t *testing.T) {
	u := layoutRoot(200)
	u.Direction = RightToLeft
	u.Box(BoxStyle{Width: 150, ContentWidth: 100}, func(b *UI) {
		if b.x != 100 || b.Width != 100 {
			t.Fatal(b.x, b.Width)
		}
		b.Columns(2)[1].next(30)
	})
	top := 30 + u.Theme.Gap
	u.Box(BoxStyle{Width: 300, Height: 50, ContentWidth: 250}, func(b *UI) {
		if got := b.visible(b.next(90)); got != (Rect{Y: top, W: 200, H: 50}) {
			t.Fatal(got)
		}
	})
	if u.y != top+50+u.Theme.Gap {
		t.Fatal(u.y)
	}
}

func TestStackInsideViewport(t *testing.T) {
	u := layoutRoot(200)
	u.view = &viewport{clip: Rect{Y: 10, W: 150, H: 100}}
	u.Stack(50, func(layer *UI) {
		layer.Columns(2)[1].next(120)
	}, func(layer *UI) {
		if layer.AvailableHeight() != 50 {
			t.Fatal(layer.AvailableHeight())
		}
		if got := layer.visible(layer.next(90)); got != (Rect{Y: 10, W: 150, H: 40}) {
			t.Fatal(got)
		}
	})
	if got := u.next(20).Y; got != 50+u.Theme.Gap {
		t.Fatal(got)
	}
}

func TestMirroredSplit(t *testing.T) {
	u := layoutRoot(416)
	u.x = 20
	u.Direction = RightToLeft
	cols := u.Split(Fixed(100), Flex(1), Flex(2))
	if cols[0].x != 336 || cols[1].x != 228 || cols[2].x != 20 || cols[2].Width != 200 {
		t.Fatal("incorrect mirrored tracks")
	}
	nested := cols[2].Columns(2)
	if nested[0].x != 124 || nested[1].x != 20 {
		t.Fatal("nested direction")
	}
	cols[0].Direction = LeftToRight
	if cols[0].alignment(AlignDefault) != AlignDefault || cols[1].alignment(AlignDefault) != AlignRight || u.alignment(AlignLeft) != AlignLeft {
		t.Fatal("direction escaped region or overrode explicit alignment")
	}
}

func TestColumnsNestedAndInterleaved(t *testing.T) {
	ui := layoutRoot(408)
	ui.x, ui.y = 20, -10
	cols := ui.Columns(2)
	cols[0].next(12)
	nested := cols[0].Columns(2)
	nested[1].next(44)
	cols[1].next(30)
	box := nested[0].next(12)
	if box.X != 20 || box.Y != 10 || box.W != 96 || nested[1].Width != 96 || cols[1].x != 228 {
		t.Fatalf("nested box %+v, sibling width %v, right x %v", box, nested[1].Width, cols[1].x)
	}
	footer := ui.next(10)
	if footer.X != 20 || footer.Y != 62 || footer.W != 408 {
		t.Fatalf("footer should follow deepest column: %+v", footer)
	}
	nested[1].Label("too late")
	if ui.err == nil || !strings.Contains(ui.err.Error(), "parent resumed") {
		t.Fatalf("expected expired column error, got %v", ui.err)
	}
}

func TestSplitWidthsAndSequentialGroups(t *testing.T) {
	ui := layoutRoot(416)
	cols := ui.Split(Fixed(100), Flex(1), Flex(2))
	for i, want := range []float32{100, 100, 200} {
		if cols[i].Width != want || cols[i].next(20).W != want {
			t.Fatalf("column %d should be %v units wide", i, want)
		}
	}
	next := ui.Split(Fixed(300), Flex(1), Fixed(500))
	if next[0].y != 28 || next[0].Width != 150 || next[1].Width != 0 || next[2].Width != 250 || next[2].x != 166 {
		t.Fatal("oversized fixed widths should share available space proportionally")
	}
}

func TestColumnsShareWidgetStateButNotStyle(t *testing.T) {
	// A zero-height viewport lets us exercise real controls without drawing.
	ui := layoutRoot(308)
	cols := ui.Columns(2)
	cols[1].Theme = Light()
	if cols[0].Theme != Dark() || ui.Theme != Dark() {
		t.Fatal("style change escaped its column")
	}
	cols[1].Button("right", "")
	cols[0].Button("left", "")
	cols[1].Close()
	if !ui.closed || len(ui.targets) != 2 || ui.targets[0].id != "right" || ui.targets[1].id != "left" {
		t.Fatal("child close or declaration order lost")
	}
	cols[0].Button("right", "")
	if ui.err == nil || !strings.Contains(ui.err.Error(), "duplicate") {
		t.Fatalf("expected duplicate ID across columns, got %v", ui.err)
	}
}

func TestColumnsInsideRow(t *testing.T) {
	ui := layoutRoot(308)
	ui.Row(func() {
		ui.Split(Fixed(20), Flex(1))[1].next(30)
	}, func() { ui.next(15) })
	if footer := ui.next(10); footer.Y != 38 || footer.W != 308 {
		t.Fatalf("legacy Row failed to finish nested group: %+v", footer)
	}
}
