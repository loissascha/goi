//go:build !sdl3

package goi

import (
	"testing"
	"time"
)

func TestHorizontalScrollCommands(t *testing.T) {
	items := testItems(20)
	var sel Selection
	var scroll HorizontalScroll
	o := CollectionOptions{CellWidth: 100, Scroll: &scroll}
	s, draw := widgetFrames(t, func(u *UI) {
		u.HorizontalCollection("movies", items, &sel, 100, o)
	})
	now := time.Time{}
	s.clock = &now
	width := s.views[0].box.W
	if scroll.CanScrollLeft() || !scroll.CanScrollRight() || scroll.MaxOffset != 2000-width || scroll.First != 0 || scroll.End != 4 {
		t.Fatal(scroll)
	}
	scroll.ScrollBy(100)
	scroll.ScrollBy(100)
	draw()
	now = now.Add(wheelDuration / 2)
	draw()
	if scroll.Offset != 150 || scroll.First != 1 || scroll.End != 6 {
		t.Fatal(scroll)
	}
	scroll.ScrollTo(300)
	draw()
	now = now.Add(wheelDuration)
	draw()
	if scroll.Offset != 300 || scroll.First != 3 || scroll.End != 7 || !scroll.CanScrollLeft() {
		t.Fatal(scroll)
	}
	scroll.JumpTo(9999)
	draw()
	if scroll.Offset != scroll.MaxOffset || scroll.End != 20 || scroll.CanScrollRight() {
		t.Fatal(scroll)
	}
	scroll.ScrollTo(0)
	draw()
	scroll.JumpTo(400 - width)
	draw()
	if scroll.End != 4 || s.views[0].xAxis.wheelMotion.active() {
		t.Fatal(scroll)
	}
	o.Reveal = "item19"
	scroll.JumpTo(0)
	draw()
	if scroll.Offset != scroll.MaxOffset || sel.Cursor != "" {
		t.Fatal(scroll, sel)
	}
	o.Reveal = ""
	items = nil
	draw()
	if scroll != (HorizontalScroll{}) {
		t.Fatal(scroll)
	}
}

func TestHorizontalScrollArrows(t *testing.T) {
	var scroll HorizontalScroll
	var sel Selection
	items := testItems(20)
	arrows := ScrollArrows{Step: 200, Style: ButtonStyle{Height: 32}}
	o := CollectionOptions{CellWidth: 100, Scroll: &scroll, Arrows: &arrows, HideScrollbar: true, ActivateOnSingleClick: true}
	var result CollectionResult
	s, draw := widgetFrames(t, func(u *UI) {
		result = u.HorizontalCollection("movies", items, &sel, 120, o)
	})
	now := time.Time{}
	s.clock = &now
	s.focus = "movies"
	box := s.views[0].box
	if box.X != s.theme.Padding+32 || box.H != 120 || s.views[0].xAxis.hasScrollbar() || len(s.targets) != 2 {
		t.Fatal(box, s.targets)
	}
	click := func(x float32) {
		t.Helper()
		y := box.Y + 60
		if target := s.targetAt(x, y); target == nil || !target.scrollArrow || !target.skipTab {
			t.Fatal("expected an arrow", target)
		}
		s.button(x, y, true)
		draw()
		s.button(x, y, false)
		draw()
		if result.Activated != "" || sel.Cursor != "" || s.focus != "movies" {
			t.Fatal(result, sel, s.focus)
		}
	}
	click(box.X + box.W + 16)
	now = now.Add(wheelDuration / 2)
	draw()
	if scroll.Offset != 150 {
		t.Fatal(scroll)
	}
	click(box.X + box.W + 16)
	now = now.Add(wheelDuration)
	draw()
	if scroll.Offset != 400 {
		t.Fatal(scroll)
	}
	click(box.X - 16)
	now = now.Add(wheelDuration)
	draw()
	if scroll.Offset != 200 {
		t.Fatal(scroll)
	}
	s.button(box.X+10, box.Y+box.H-1, true)
	if s.scrollDrag != "" || s.capture != "movies" {
		t.Fatal("hidden scrollbar captured click", s.scrollDrag, s.capture)
	}
	s.button(box.X+10, box.Y+box.H-1, false)
	draw()
	if result.Activated != "item2" {
		t.Fatal(result)
	}
	items = items[:3]
	draw()
	if len(s.targets) != 1 || s.views[0].box.X != s.theme.Padding || scroll.CanScrollLeft() || scroll.CanScrollRight() {
		t.Fatal(s.targets, scroll)
	}
}

func TestHorizontalScrollHover(t *testing.T) {
	items := testItems(12)
	var sel Selection
	var scroll HorizontalScroll
	arrow := ScrollArrows{OnHover: true, RightIcon: leftChevron()}
	o := CollectionOptions{Scroll: &scroll, Arrows: &arrow, ActivateOnSingleClick: true}
	s, draw := widgetFrames(t, func(u *UI) {
		u.SetAccessibility(AccessibilityOptions{ReducedMotion: true})
		u.Scope("home", func(u *UI) {
			u.HorizontalCollection("movies", items, &sel, 100, o)
		})
	})
	v := s.views[0]
	if len(s.targets) != 1 || v.box.X != s.theme.Padding || !v.xAxis.hasScrollbar() {
		t.Fatal(v.box, s.targets)
	}
	x, y := v.box.X+v.box.W-10, v.box.Y+v.box.H/2
	s.motion(x, y)
	draw()
	if len(s.targets) != 2 || !s.targetAt(x, y).scrollArrow {
		t.Fatal(s.targets)
	}
	s.button(x, y, true)
	s.button(x, y, false)
	s.motion(0, 0)
	draw()
	if len(s.targets) != 1 || scroll.Offset != 120 || sel.Cursor != "" || s.views[0].xAxis.wheelMotion.active() {
		t.Fatal(s.targets, scroll, sel)
	}
	s.motion(x, y)
	draw()
	if len(s.targets) != 3 {
		t.Fatal(s.targets)
	}
	scroll.ScrollTo(5000)
	draw()
	if len(s.targets) != 2 || s.targetAt(x, y).scrollArrow || scroll.CanScrollRight() {
		t.Fatal(s.targets, scroll)
	}
}

func TestHorizontalScrollToolbar(t *testing.T) {
	items := testItems(40)
	var scroll, other HorizontalScroll
	var a, b Selection
	s, draw := widgetFrames(t, func(u *UI) {
		u.SetAccessibility(AccessibilityOptions{ReducedMotion: true})
		if u.Toolbar([]Tool{{ID: "next", Label: "Next", Disabled: !scroll.CanScrollRight()}}) == "next" {
			scroll.ScrollBy(240)
		}
		u.HorizontalCollection("movies", items, &a, 100, CollectionOptions{Scroll: &scroll})
		u.Space(300)
		u.HorizontalCollection("other", items, &b, 100, CollectionOptions{Scroll: &other})
	})
	draw()
	s.button(30, 30, true)
	s.button(30, 30, false)
	draw()
	if scroll.Offset != 240 || scroll.First != 2 || other.Offset != 0 || other.First != other.End {
		t.Fatal(scroll, other)
	}
	s.motion(50, 90)
	s.scrollPrecise(25, 0)
	draw()
	if scroll.Offset != 265 || a.Cursor != "" {
		t.Fatal(scroll, a)
	}
}
