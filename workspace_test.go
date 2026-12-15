//go:build !sdl3

package goi

import "testing"

func TestNumberFieldDraftAndBounds(t *testing.T) {
	n := 6
	s, draw := widgetFrames(t, func(u *UI) { u.NumberField("gain", &n, -10, 10) })
	s.focus = "gain"
	s.send("gain", action{key: keySelectAll})
	s.send("gain", action{text: "-"})
	draw()
	if n != 6 {
		t.Fatal("partial sign changed value")
	}
	s.send("gain", action{text: "8"})
	s.send("gain", action{text: "xyz"})
	draw()
	if n != -8 {
		t.Fatalf("draft lost or invalid input accepted: %d", n)
	}
	for range 4 {
		s.send("gain", action{key: keyDown})
	}
	draw()
	if n != -10 {
		t.Fatalf("lower bound: %d", n)
	}
	s.button(360, 35, true)
	s.button(360, 35, false)
	draw()
	if n != -9 {
		t.Fatalf("step button: %d", n)
	}
}

func TestTreeFollowsKeysAndStableIDs(t *testing.T) {
	nodes := []TreeNode{{ID: "a", Label: "A", Children: []TreeNode{{ID: "one", Label: "1"}, {ID: "two", Label: "2"}}}}
	selected := "a"
	s, draw := widgetFrames(t, func(u *UI) { u.TreeView("files", nodes, &selected, 76) })
	s.focus = "files"
	for _, k := range []key{keyRight, keyRight, keyDown} {
		s.send("files", action{key: k})
	}
	draw()
	if !nodes[0].Expanded || selected != "two" || s.views[0].offset != 38 {
		t.Fatalf("selection %q, scroll %v", selected, s.views[0].offset)
	}
	children := nodes[0].Children
	children[0], children[1] = children[1], children[0]
	draw()
	if selected != "two" {
		t.Fatal("reordering changed selection")
	}
	s.send("files", action{key: keyLeft})
	s.send("files", action{key: keyLeft})
	draw()
	if selected != "a" || nodes[0].Expanded || s.views[0].offset != 0 {
		t.Fatal("failed to return to parent and collapse")
	}
}

func TestSplitterGroupAndToggle(t *testing.T) {
	ratio := float32(0.5)
	var enabled bool
	s, draw := widgetFrames(t, func(u *UI) {
		panes := u.Splitter("split", &ratio, 80)
		panes[0].GroupBox("General", func(body *UI) {
			body.Toggle("on", "Enabled", &enabled)
			body.Columns(2)[1].Label("Details")
		})
		panes[1].Label("Preview")
		u.Button("after", "After")
	})
	if s.hit(200, 40) != "split" || s.hit(45, 90) != "on" || s.hit(45, 185) != "after" {
		t.Fatalf("group layout %+v", s.targets)
	}
	s.button(45, 90, true)
	s.button(45, 90, false)
	s.button(200, 40, true)
	s.motion(500, 40)
	s.button(500, 40, false)
	draw()
	if !enabled || ratio != 0.9 {
		t.Fatalf("toggle %v, fraction %v", enabled, ratio)
	}
	s.send("split", action{key: keyLeft})
	draw()
	if ratio >= 0.9 {
		t.Fatal("divider ignored left arrow")
	}
}

func TestMenuBarCompactHeadings(t *testing.T) {
	items := []MenuItem{{Label: "Options"}}
	s, draw := widgetFrames(t, func(u *UI) {
		u.MenuBar("bar", []MenuItem{
			{Label: "Receiver", Submenu: items},
			{Label: "View", Submenu: items},
		})
	})
	click := func(x float32) {
		s.button(x, 35, true)
		s.button(x, 35, false)
		draw()
	}
	click(350)
	if s.focus == "bar" || s.popup != nil {
		t.Fatal("empty space after headings captured a click")
	}
	click(40)
	if s.popup == nil || s.popup.header != 0 {
		t.Fatal("Receiver did not open")
	}
	first := s.popup.heading
	next := first.X + first.W
	click(next + 1)
	if s.popup == nil || s.popup.header != 1 || s.popup.box.X != next || s.popup.heading.W >= first.W {
		t.Fatal("View should be narrower and open directly beside Receiver")
	}
	s.send("bar", action{key: keyLeft})
	draw()
	if s.popup == nil || s.popup.heading != first || s.popup.box.X != first.X {
		t.Fatal("keyboard navigation lost the Receiver anchor")
	}
}

func TestMenusOverlayAndCurrentActions(t *testing.T) {
	var calls, underlying int
	version := 1
	s, draw := widgetFrames(t, func(u *UI) {
		current := version
		items := []MenuItem{
			{Label: "Unavailable", Disabled: true, Action: func() { t.Fatal("disabled action") }},
			{Label: "More", Submenu: []MenuItem{{Label: "Apply", Action: func() { calls += current }}}},
		}
		u.MenuBar("bar", []MenuItem{{Label: "File", Submenu: items}})
		if u.Button("target", "Options") {
			underlying++
		}
		u.ContextMenu("target", items)
	})
	click := func(x, y float32) { s.button(x, y, true); s.button(x, y, false); draw() }
	click(40, 35)
	click(40, 80)
	if underlying != 0 || s.popup == nil {
		t.Fatal("disabled popup item leaked through to button")
	}
	click(40, 110)
	version = 2
	click(40, 110)
	if calls != 2 || s.popup != nil {
		t.Fatalf("expected one current action: %d", calls)
	}
	s.contextClick(375, 80)
	draw()
	if s.popup == nil || s.popup.box.X+s.popup.box.W > 400 {
		t.Fatal("context menu outside window")
	}
	for _, k := range []key{keyDown, keyRight, keyEnd, keyDown, keyDown, keyEnter} {
		s.send("target", action{key: k})
	}
	draw()
	if calls != 4 || underlying != 0 {
		t.Fatalf("context action: %d, underlying: %d", calls, underlying)
	}
	s.contextClick(40, 80)
	draw()
	s.escape()
	draw()
	if s.popup != nil || s.focus != "target" {
		t.Fatal("escape should dismiss only the menu")
	}
}
