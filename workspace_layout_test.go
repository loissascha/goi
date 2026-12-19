//go:build !sdl3

package goi

import (
	"fmt"
	"testing"
)

func TestCommandPalette(t *testing.T) {
	tools := []Tool{
		{ID: "blocked", Label: "Save", Disabled: true},
		{ID: "first", Label: "Save copy", Tooltip: "Quick checkpoint", Shortcut: Shortcut{Mods: ModShortcut, Key: 'S'}},
		{ID: "second", Label: "Save as", Tooltip: "Quick export"},
		{ID: "third", Label: "Open"},
	}
	open := false
	var ran []string
	s, draw := widgetFrames(t, func(u *UI) {
		u.Button("behind", "Behind")
		u.CommandPalette("palette", &open, tools, func(id string) { ran = append(ran, id) })
	})
	s.focus = "behind"
	open = true
	draw()
	search := s.focus
	if search == "" || search == "behind" || s.palette.cursor.Cursor != "first" {
		t.Fatal("opening", search, s.palette)
	}
	s.send(search, action{text: "QUICK save"})
	s.send(search, action{key: keyDown})
	draw()
	if s.focus != search || s.palette.cursor.Cursor != "second" {
		t.Fatal("navigation", s.focus, s.palette)
	}
	s.send(search, action{key: keyEnter})
	draw()
	if open || len(ran) != 1 || ran[0] != "second" {
		t.Fatal(open, ran)
	}
	draw()
	if s.focus != "behind" || s.palette != nil {
		t.Fatal("focus restoration", s.focus)
	}
	open = true
	draw()
	if s.palette.query != "" {
		t.Fatal("stale query")
	}
	s.send(search, action{text: "absent"})
	s.send(search, action{key: keyEnter})
	draw()
	if !open || len(ran) != 1 || s.palette.cursor.Cursor != "" {
		t.Fatal("no results", s.palette)
	}
	s.escape()
	draw()
	if open || s.palette != nil || s.focus != "behind" {
		t.Fatal("escape")
	}
	open = true
	draw()
	tools[1].Disabled = true
	s.send(s.focus, action{key: keyEnter})
	draw()
	if !open || len(ran) != 1 || s.palette.cursor.Cursor != "second" {
		t.Fatal("disabled selection", s.palette)
	}
	var box Rect
	for _, target := range s.targets {
		if target.collection != nil {
			box = target.box
		}
	}
	s.button(box.X+12, box.Y+10, true)
	s.button(box.X+12, box.Y+10, false)
	draw()
	if open || len(ran) != 2 || ran[1] != "second" {
		t.Fatal("click", box, open, ran)
	}
}

func TestPaletteScroll(t *testing.T) {
	tools := make([]Tool, 40)
	for j := range tools {
		tools[j] = Tool{ID: fmt.Sprint(j), Label: fmt.Sprintf("Command %d", j)}
	}
	open := true
	var ran string
	s, draw := widgetFrames(t, func(u *UI) {
		u.CommandPalette("commands", &open, tools, func(id string) { ran = id })
	})
	for range 30 {
		s.send(s.focus, action{key: keyDown})
	}
	draw()
	if s.palette.cursor.Cursor != "30" {
		t.Fatal(s.palette.cursor)
	}
	for _, target := range s.targets {
		if target.collection != nil {
			if target.collection.hit(target.box.X+10, target.box.Y+target.box.H-4).id != "30" {
				t.Fatal("cursor was not revealed")
			}
		}
	}
	s.send(s.focus, action{key: keyEnter})
	draw()
	if ran != "30" || open {
		t.Fatal(ran, open)
	}
}

func TestPaletteModalShortcuts(t *testing.T) {
	open := false
	tools := []Tool{{ID: "new", Label: "New", Shortcut: Shortcut{Mods: ModShortcut, Key: 'N'}}}
	var fired string
	s, draw := widgetFrames(t, func(u *UI) {
		fired = u.ConfiguredToolbar(tools, []string{})
		if u.Shortcut(ModShortcut, 'K') {
			open = true
		}
		u.CommandPalette("palette", &open, tools, func(id string) { fired = id })
	})
	s.keyPress('k', ModShortcut)
	draw()
	s.keyPress('n', ModShortcut)
	draw()
	if fired != "" || !open {
		t.Fatal("background shortcut", fired)
	}
	// Use a smaller modal inside the test window to exercise outside input.
	s.modalBox = Rect{X: 20, Y: 20, W: 360, H: 260}
	s.button(2, 2, true)
	s.button(2, 2, false)
	draw()
	if open || fired != "" || s.palette != nil {
		t.Fatal("outside dismissal", open, fired)
	}
}

func TestConfiguredToolbar(t *testing.T) {
	tools := []Tool{{ID: "a", Label: "A"}, {ID: "b", Label: "B", Shortcut: Shortcut{Mods: ModShortcut, Key: 'B'}}, {ID: "c", Label: "C"}}
	order := []string{"c", "unknown", "a", "a"}
	var fired string
	s, draw := widgetFrames(t, func(u *UI) { fired = u.ConfiguredToolbar(tools, order) })
	if len(s.targets) != 2 || s.targets[0].id != "c" || s.targets[1].id != "a" {
		t.Fatal(s.targets)
	}
	s.keyPress('b', ModShortcut)
	draw()
	if fired != "b" {
		t.Fatal("hidden shortcut", fired)
	}
	tools[1].Disabled = true
	s.keyPress('b', ModShortcut)
	order = []string{}
	draw()
	if fired != "" || len(s.targets) != 0 {
		t.Fatal(fired, len(s.targets))
	}
	order = nil
	draw()
	if len(s.targets) != 2 || s.targets[0].id != "a" {
		t.Fatal("default order", s.targets)
	}
}

func TestSidebarLayout(t *testing.T) {
	state := SidebarState{Fraction: .4}
	o := SidebarOptions{MinContent: 80, MinSidebar: 60}
	var main, side Rect
	s, draw := widgetFrames(t, func(u *UI) {
		content, bar := u.Sidebar("divider", &state, 100, o)
		if content.AvailableHeight() != 100 {
			t.Fatal(content.AvailableHeight())
		}
		if bar != nil {
			bar.Button("settings", "Settings")
			side = bar.State("settings").Bounds
		} else {
			side = Rect{}
		}
		content.Button("content", "Content")
		main = content.State("content").Bounds
		u.Button("next", "Next")
		if u.State("next").Bounds.Y != main.Y+100+u.Theme.Gap {
			t.Fatal("height")
		}
	})
	if main.X >= side.X || main.W <= side.W {
		t.Fatal(main, side)
	}
	s.send("divider", action{key: keyLeft})
	draw()
	if state.Fraction <= .4 {
		t.Fatal("keyboard resize", state)
	}
	want := state.Fraction
	state.Hidden = true
	draw()
	if side.W != 0 || main.W != 360 || len(s.targets) != 2 {
		t.Fatal("collapse", main, side)
	}
	o.Left = true
	state.Hidden = false
	draw()
	if main.X <= side.X || state.Fraction != want {
		t.Fatal(main, side, state)
	}
	o.MinSidebar = 290
	draw()
	if state.Fraction != want || side.W < 260 {
		t.Fatal("temporary clamp", state, side)
	}
	o.MinSidebar = 60
	s.send("divider", action{key: keyEnter})
	draw()
	if state.Fraction != .3 {
		t.Fatal("reset", state)
	}
	x, y := side.X+side.W+13, side.Y+10
	s.button(x, y, true)
	s.motion(x+50, y)
	draw()
	if state.Fraction < .4 {
		t.Fatal("drag", state)
	}
	s.escape()
	draw()
	if state.Fraction != .3 {
		t.Fatal("canceled drag", state)
	}
}
