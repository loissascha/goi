//go:build !sdl3

package goi

import "testing"

func TestDocumentTabs(t *testing.T) {
	tabs := []DocumentTab{{ID: "a", Label: "Same", Dirty: true}, {ID: "b", Label: "Same"}, {ID: "c", NoClose: true}, {ID: "d", Disabled: true}}
	active := "a"
	var r DocumentTabsResult
	var text string
	s, draw := widgetFrames(t, func(u *UI) {
		r = u.DocumentTabs("tabs", tabs, &active, DocumentTabsOptions{Shortcuts: true})
		u.TextField("edit", "", &text)
	})
	click := func(x float32) { s.button(x, 40, true); s.button(x, 40, false); draw() }
	click(181)
	if r.Close != "a" || active != "a" || len(tabs) != 4 {
		t.Fatal(r, active)
	}
	draw()
	if r.Close != "" {
		t.Fatal("repeated close")
	}
	s.button(70, 40, true)
	s.motion(230, 40)
	draw()
	s.escape()
	draw()
	if tabs[0].ID != "a" || s.capture != "" {
		t.Fatal(tabs)
	}
	s.button(70, 40, true)
	draw()
	s.button(230, 40, false)
	draw()
	if !r.Reordered || tabs[1].ID != "a" || active != "a" {
		t.Fatal(tabs, r)
	}
	click(365)
	if s.targets[0].documents.first != 1 || active != "a" {
		t.Fatal("overflow", active)
	}
	click(240)
	if active != "c" || !r.Changed {
		t.Fatal(r, active)
	}
	s.send("tabs", action{key: keyDelete})
	draw()
	if r.Close != "" {
		t.Fatal("closed protected tab")
	}
	s.focus = "edit"
	in := s.backendInput()
	in.SetMods(ModCtrl)
	in.Track(2, KeyTab, 0, true, false)
	in.Tab(false, 300)
	in.Track(2, 0, 0, false, false)
	draw()
	if active != "b" || s.focus != "edit" {
		t.Fatal("cycle", active, s.focus)
	}
	in.SetMods(ModCtrl | ModShift)
	in.Track(2, KeyTab, 0, true, false)
	in.Track(2, 0, 0, false, false)
	draw()
	if active != "c" {
		t.Fatal(active)
	}
	in.SetMods(0)
	s.send("tabs", action{key: keyLeft})
	draw()
	in.Command('w', ModShortcut, false)
	draw()
	if r.Close != "a" || active != "a" {
		t.Fatal(r, active)
	}
	in.SetMods(ModShift)
	s.send("tabs", action{key: keyRight, shift: true})
	draw()
	if !r.Reordered || tabs[2].ID != "a" || active != "a" {
		t.Fatal(r, tabs)
	}
	tabs = nil
	draw()
	if active != "" || !r.Changed {
		t.Fatal(active)
	}
}

func TestToolbarAndProperties(t *testing.T) {
	tools := []Tool{{ID: "a", Label: "One", Width: 200, Disabled: true, Shortcut: Shortcut{Mods: ModShortcut, Key: 'A'}}, {ID: "b", Label: "Two", Width: 200, Shortcut: Shortcut{Mods: ModShortcut, Key: 'B'}}}
	var fired string
	open, mixed, value := true, true, true
	var box WidgetState
	s, draw := widgetFrames(t, func(u *UI) {
		fired = u.Toolbar(tools)
		u.PropertyGroup("group", "Properties", &open, func(g *UI) {
			g.Property("Visibility", 90, func(v *UI) {
				if v.MixedCheckbox("check", "Visible", &value, mixed) {
					mixed = false
				}
				box = v.State("check")
			})
		})
		u.StatusBar(StatusItem{Text: "Ready"}, StatusItem{Text: "Active", Width: Fixed(90)})
	})
	if s.hit(35, 30) != "" || s.hit(35, 80) != "b" || box.Bounds.X != 118 {
		t.Fatal(s.targets, box)
	}
	s.keyPress('a', ModShortcut)
	draw()
	if fired != "" {
		t.Fatal(fired)
	}
	s.keyPress('b', ModShortcut)
	draw()
	if fired != "b" {
		t.Fatal(fired)
	}
	s.button(138, 170, true)
	s.button(138, 170, false)
	draw()
	if !box.Changed || mixed || !value {
		t.Fatal(box, mixed, value)
	}
	s.send(s.focus, action{key: keySpace})
	draw()
	if value || !box.Changed {
		t.Fatal(value, box)
	}
	s.send("group", action{key: keyEnter})
	draw()
	if open || s.hit(138, 170) != "" {
		t.Fatal(open)
	}
}

func TestPopoverFocusAndDismissal(t *testing.T) {
	var open, canceled, behind bool
	var anchor WidgetState
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea("outer", 55, nil, func(v *UI) {
			if v.Button("show", "Show") {
				open = true
			}
			canceled = v.Popover("show", &open, func(p *UI) {
				p.Button("one", "One")
				if p.Button("done", "Done") {
					open = false
				}
			}, PopoverOptions{Width: 230, Height: 116})
			anchor = v.State("show")
		})
		behind = u.Button("one", "Behind")
	})
	click := func(x, y float32) { s.button(x, y, true); s.button(x, y, false); draw() }
	click(60, 40)
	first := s.focus
	if !open || !anchor.EditStarted || first == "" || first == "one" || s.hit(45, 99) != first || !s.views[0].disabled {
		t.Fatal(open, first, anchor, s.targets)
	}
	s.tab(false, 300)
	draw()
	if s.focus == first {
		t.Fatal("tab trapped on first button")
	}
	s.escape()
	draw()
	if open || !canceled || !anchor.EditCanceled || s.focus != "show" {
		t.Fatal(anchor, s.focus)
	}
	click(60, 40)
	click(345, 104)
	if behind || open || canceled || !anchor.EditCommitted || s.focus != "show" {
		t.Fatal(behind, open, anchor)
	}
	click(60, 40)
	click(55, 140)
	if open || !anchor.EditCommitted {
		t.Fatal(anchor)
	}
}

func TestPopoverInsideModal(t *testing.T) {
	modal, open := true, false
	s, draw := widgetFrames(t, func(u *UI) {
		u.Modal("dialog", &modal, ModalOptions{}, func(m *UI) {
			if m.Button("anchor", "Open") {
				open = true
			}
			m.Popover("anchor", &open, func(v *UI) { v.Button("inner", "Inner") })
		})
	})
	s.send("anchor", action{key: keyEnter})
	draw()
	if !open || s.panel == nil {
		t.Fatal("no panel")
	}
	s.escape()
	draw()
	if !modal || open || s.focus != "anchor" {
		t.Fatal(modal, open, s.focus)
	}
	s.escape()
	draw()
	if modal {
		t.Fatal("modal not dismissed")
	}
}
