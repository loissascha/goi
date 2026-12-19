//go:build !sdl3

package goi

import (
	"strings"
	"testing"
)

func TestDockSpace(t *testing.T) {
	var d Dock
	var drawn string
	panes := []DockPane{{ID: "a", Side: DockLeft}, {ID: "b", Side: DockLeft}, {ID: "c", Side: DockRight}}
	for i, p := range panes {
		panes[i].Draw = func(u *UI) { drawn += p.ID; u.Button("same", "Tool") }
	}
	var width float32
	s, draw := widgetFrames(t, func(u *UI) {
		drawn = ""
		body := u.DockSpace("dock", &d, panes, 180)
		width = body.AvailableWidth()
		if body.AvailableHeight() != 180 {
			t.Fatal("height", body.AvailableHeight())
		}
		body.Button("same", "Center")
		u.Button("after", "After")
		if u.State("after").Bounds.Y != u.Theme.Padding+180+u.Theme.Gap {
			t.Fatal("layout")
		}
	})
	if drawn != "ac" || width <= 0 {
		t.Fatal(drawn, width)
	}
	tab := func(side DockSide) target {
		for _, v := range s.targets {
			if v.documents != nil && strings.HasSuffix(v.id, scopeKey(string(side))+":tabs") {
				return v
			}
		}
		t.Fatal("missing strip", side)
		return target{}
	}
	left := tab(DockLeft)
	s.send(left.id, action{key: keyRight, shift: true})
	draw()
	if d.Layout.Panes[0].ID != "b" || drawn != "ac" {
		t.Fatal(d.Layout, drawn)
	}
	cell := tab(DockLeft).documents.cells[0]
	s.button(cell.box.X+3, cell.box.Y+3, true)
	s.motion(365, 120)
	draw()
	s.escape()
	draw()
	if d.Layout.find(cell.id).Side != DockLeft {
		t.Fatal("canceled drag")
	}
	s.button(cell.box.X+3, cell.box.Y+3, true)
	s.button(365, 120, false)
	draw()
	draw()
	if d.Layout.find(cell.id).Side != DockRight || d.Layout.RightActive != cell.id {
		t.Fatal("drop", d.Layout)
	}
	for i := range d.Layout.Panes {
		d.Layout.Panes[i].Hidden = true
	}
	draw()
	if drawn != "" || width != 360 {
		t.Fatal(drawn, width)
	}
	d.Layout.Show("c")
	draw()
	if drawn != "c" || width >= 360 {
		t.Fatal(drawn, width)
	}
}
