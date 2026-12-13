package goi

import "testing"

func TestCaptureRequiresReleaseInside(t *testing.T) {
	i := input{actions: map[string][]action{}, targets: []target{
		{id: "left", box: Rect{W: 50, H: 30}},
		{id: "right", box: Rect{X: 50, W: 50, H: 30}},
	}}
	i.button(10, 12, true)
	i.button(50, 12, false)
	if activated(i.actions["left"]) || activated(i.actions["right"]) || i.capture != "" {
		t.Fatal("drag across shared edge must cancel activation")
	}
	i.button(60, 12, true)
	i.button(60, 12, false)
	if !activated(i.actions["right"]) || i.focus != "right" {
		t.Fatal("quick click lost")
	}
}

func TestTabWrap(t *testing.T) {
	i := input{targets: []target{{id: "one"}, {id: "two"}}}
	i.tab(true)
	if i.focus != "two" {
		t.Fatal(i.focus)
	}
	i.tab(false)
	if i.focus != "one" {
		t.Fatal(i.focus)
	}
}

func TestNestedRowResumesBelowTallestColumn(t *testing.T) {
	u := UI{Theme: Dark(), w: 108}
	var a, b Rect
	u.Row(func() { a = u.next(20); u.next(20) }, func() { u.Row(func() { b = u.next(8) }) })
	if a.W != 50 || b.X != 58 || b.W != 50 || u.y != 56 || u.w != 108 || u.x != 0 {
		t.Fatal(a, b, u.y)
	}
}
