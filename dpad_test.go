//go:build !sdl3

package goi

import (
	"fmt"
	"testing"
)

func TestFireTVEditor(t *testing.T) {
	text := "220"
	password := false
	s, draw := widgetFrames(t, func(u *UI) {
		u.TextField("hz", "", &text, TextFieldOptions{Password: password})
	})
	in := s.backendInput()
	s.wantHandles = true
	in.DPad(keyDown, 300)
	in.DPad(keyEnter, 300)
	draw()
	if p := in.EditorText(); p.Text != "220" || p.Cursor != 3 {
		t.Fatal(p)
	}
	// Fire TV's Entfernen requests Integer.MAX_VALUE units in both directions.
	in.Key(keyLeft, false)
	in.DeleteSurrounding(1<<31-1, 1<<31-1, false)
	if len(s.actions["hz"]) != 2 {
		t.Fatal("expected one arrow and one delete")
	}
	draw()
	if text != "" || in.EditorText().Text != "" {
		t.Fatal(text)
	}
	s.send("hz", action{undo: true})
	draw()
	if text != "220" || in.EditorText().Cursor != 2 {
		t.Fatal(text, in.EditorText())
	}
	password = true
	draw()
	if in.EditorText().Text != "" {
		t.Fatal("password exposed to keyboard preview")
	}
}

func TestDPadSpatialFocus(t *testing.T) {
	var checked bool
	s, draw := widgetFrames(t, func(u *UI) {
		c := u.Columns(2)
		c[0].Button("left", "Left")
		c[0].Button("below", "Below")
		c[1].Button("right", "Right")
		c[1].Disabled(true, func(d *UI) { d.Button("disabled", "Disabled") })
		c[1].Checkbox("check", "Check", &checked)
	})
	in := s.backendInput()
	in.DPad(keyNone, 300)
	draw()
	if s.focus != "left" || !s.keyboardFocus {
		t.Fatal(s.focus)
	}
	// Declaration order is column-major. Move across, skip the disabled
	// neighbor, and hold Down at the edge without wrapping.
	for _, k := range []key{keyRight, keyDown, keyDown, keyEnter} {
		in.DPad(k, 300)
	}
	draw()
	if !checked || s.focus != "check" {
		t.Fatal(checked, s.focus)
	}
	in.DPad(keyUp, 300)
	in.DPad(keyLeft, 300)
	if s.focus != "left" {
		t.Fatal(s.focus)
	}
}

func TestDPadTabs(t *testing.T) {
	page := 1
	var changed, profile bool
	s, draw := widgetFrames(t, func(u *UI) {
		c := u.Columns(3)
		c[0].Button("logo", "Logo")
		changed = c[1].Tabs("pages", []string{"A", "B", "C"}, &page)
		profile = c[2].Button("profile", "Profile")
		u.Button("content", "Content")
	})
	in := s.backendInput()
	check := func(focus string, index, active int, change bool, keys ...key) {
		t.Helper()
		for _, k := range keys {
			in.DPad(k, 300)
		}
		draw()
		if s.focus != focus || page != active || changed != change ||
			index >= 0 && (s.remoteTabID != focus || s.remoteTabIndex != index) {
			t.Fatalf("focus %q, browsing %q[%d], page %d, changed %v", s.focus, s.remoteTabID, s.remoteTabIndex, page, changed)
		}
	}
	check("logo", -1, 1, false, keyNone)
	check("pages", 0, 1, false, keyRight)
	check("pages", 2, 1, false, keyRight, keyRight)
	check("profile", -1, 1, false, keyRight, keyEnter)
	if !profile {
		t.Fatal("Select did not reach Profile")
	}
	check("pages", 2, 1, false, keyLeft)
	check("pages", 1, 2, true, keyEnter, keyLeft)
	check("content", -1, 2, false, keyDown)
	check("pages", 2, 2, false, keyUp)
	check("logo", -1, 2, false, keyLeft, keyLeft, keyLeft)
	check("pages", 2, 1, true, keyRight, keyRight, keyEnter, keyRight)
	in.Key(keyRight, false)
	draw()
	if page != 2 || !changed {
		t.Fatal("keyboard arrow should immediately activate the next page")
	}
	box := s.targets[1].tabs[0].box
	s.button(box.X+5, box.Y+5, true)
	s.button(box.X+5, box.Y+5, false)
	draw()
	if page != 0 || !changed {
		t.Fatal("one click should activate the tab")
	}
}

func TestDPadTabItemsRTL(t *testing.T) {
	page := 0
	tabs := []Tab{{Label: "A"}, {Label: "B", Disabled: true}, {Label: "C"}}
	s, draw := widgetFrames(t, func(u *UI) {
		u.Direction = RightToLeft
		u.TabItems("pages", tabs, &page)
	})
	in := s.backendInput()
	in.DPad(keyNone, 300)
	draw()
	in.DPad(keyLeft, 300)
	in.DPad(keyLeft, 300) // No neighbor: stay at the visual left edge.
	draw()
	if page != 0 || s.remoteTabIndex != 2 {
		t.Fatal(page, s.remoteTabIndex)
	}
	in.DPad(keyEnter, 300)
	tabs[2].Disabled = true
	draw()
	if page != 0 || s.remoteTabIndex != 0 {
		t.Fatal("disabled before activation", page, s.remoteTabIndex)
	}
}

func sliderRowFrames(t testing.TB) (*windowState, func(), *float32, *WidgetState) {
	t.Helper()
	level := float32(5)
	var state WidgetState
	s, draw := widgetFrames(t, func(u *UI) {
		row := u.Columns(3)
		row[0].Button("before", "Before")
		row[1].Slider("level", &level, 0, 10, SliderOptions{Step: 1})
		state = row[1].State("level")
		row[2].Button("after", "After")
		u.Button("below", "Below")
	})
	s.focus = "before"
	return s, draw, &level, &state
}

func BenchmarkDPadSlider(b *testing.B) {
	s, draw, _, _ := sliderRowFrames(b)
	s.dpad(keyRight, 300)
	s.dpad(keyEnter, 300)
	draw()
	b.ReportAllocs()
	for b.Loop() {
		s.dpad(keyRight, 300)
		draw()
		s.dpad(keyLeft, 300)
		draw()
	}
}

func TestDPadSliderNavigation(t *testing.T) {
	s, draw, level, state := sliderRowFrames(t)
	for range 2 {
		s.dpad(keyRight, 300)
	}
	draw()
	if s.focus != "after" || *level != 5 {
		t.Fatal("navigation changed the slider", s.focus, *level)
	}
	s.dpad(keyLeft, 300)
	s.dpad(keyEnter, 300)
	s.dpad(keyRight, 300)
	s.dpad(keyDown, 300)
	draw()
	if s.focus != "level" || *level != 6 || !state.EditStarted || state.EditCommitted {
		t.Fatal(s.focus, *level, state)
	}
	s.dpad(keyRight, 300)
	s.dpad(keyEnter, 300)
	s.dpad(keyLeft, 300)
	draw()
	if s.focus != "before" || *level != 7 || !state.EditCommitted || state.EditStarted {
		t.Fatal(s.focus, *level, state)
	}
	s.dpad(keyRight, 300)
	s.dpad(keyEnter, 300)
	s.dpad(keyLeft, 300)
	draw()
	if *level != 6 || !s.back() {
		t.Fatal(*level)
	}
	draw()
	if s.focus != "level" || *level != 7 || !state.EditCanceled || s.back() {
		t.Fatal(s.focus, *level, state)
	}
}

func TestDPadVerticalRangeSlider(t *testing.T) {
	lo, hi := float32(2), float32(7)
	s, draw := widgetFrames(t, func(u *UI) {
		u.Button("before", "Before")
		u.RangeSlider("range", &lo, &hi, 0, 10, SliderOptions{Vertical: true, Height: 100, Step: 1})
		u.Button("after", "After")
	})
	s.focus = "before"
	press := func(keys ...key) {
		for _, k := range keys {
			s.dpad(k, 300)
		}
		draw()
	}
	press(keyDown, keyDown)
	if s.focus != "after" || lo != 2 || hi != 7 {
		t.Fatal(s.focus, lo, hi)
	}
	press(keyUp, keyEnter, keyUp, keyRight, keyDown, keyDown)
	if s.focus != "range" || lo != 3 || hi != 5 {
		t.Fatal(s.focus, lo, hi)
	}
	if !s.back() {
		t.Fatal("Back escaped range adjustment")
	}
	press(keyUp)
	if s.focus != "before" || lo != 2 || hi != 7 {
		t.Fatal(s.focus, lo, hi)
	}
}

func TestDPadSliderExit(t *testing.T) {
	s, draw, level, state := sliderRowFrames(t)
	in := s.backendInput()
	in.DPad(keyRight, 300)
	in.DPad(keyEnter, 300)
	in.DPad(keyRight, 300)
	if !in.Back() {
		t.Fatal("queued Back escaped slider")
	}
	draw()
	if *level != 5 || !state.EditCanceled {
		t.Fatal(*level, state)
	}
	in.Key(keyRight, false)
	draw()
	if *level != 6 || !state.EditCommitted {
		t.Fatal("keyboard lost direct adjustment", *level, state)
	}
	in.DPad(keyEnter, 300)
	draw()
	in.Tab(false, 300)
	in.DPad(keyLeft, 300)
	in.DPad(keyLeft, 300)
	draw()
	if s.focus != "before" || *level != 6 || !state.EditCommitted {
		t.Fatal("Tab left remote adjustment active", s.focus, *level, state)
	}
}

func TestDPadEditorSliderAndBack(t *testing.T) {
	var text string
	var level float32
	var count int
	var open bool
	s, draw := widgetFrames(t, func(u *UI) {
		u.TextField("edit", "Name", &text)
		u.Slider("level", &level, 0, 10, SliderOptions{Step: 1})
		if u.Button("open", "Open") {
			open = true
		}
		u.Modal("dialog", &open, ModalOptions{}, func(m *UI) {
			m.NumberField("count", &count, 0, 10)
			m.Button("ok", "OK")
		})
	})
	in := s.backendInput()
	in.DPad(keyDown, 300)
	draw()
	if in.Editing() || s.focus != "edit" {
		t.Fatal("browsing a field should not open the keyboard")
	}
	in.DPad(keyEnter, 300)
	if !in.Editing() {
		t.Fatal("Select did not enter the field")
	}
	in.Text("A")
	draw()
	if text != "A" || !in.Back() || in.Editing() {
		t.Fatal(text, s.focus)
	}
	in.DPad(keyDown, 300)
	in.DPad(keyEnter, 300)
	in.DPad(keyRight, 300)
	draw()
	if level != 1 || s.focus != "level" {
		t.Fatal(level, s.focus)
	}
	in.DPad(keyEnter, 300)
	in.DPad(keyDown, 300)
	in.DPad(keyEnter, 300)
	draw()
	if !open || s.focus != "count" || in.Editing() || !in.Back() {
		t.Fatal(open, s.focus)
	}
	draw()
	if open || s.focus != "open" || in.Back() {
		t.Fatal("Back should restore focus, then allow the host to close")
	}
}

func TestDPadReveal(t *testing.T) {
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea("items", 120, nil, func(v *UI) {
			for j := range 12 {
				v.Button(fmt.Sprint(j), "Item")
			}
		})
	})
	for range 12 {
		s.dpad(keyDown, 300)
	}
	draw()
	last := s.targets[len(s.targets)-1]
	if s.focus != "11" || last.box.H != last.full.H {
		t.Fatal(s.focus, last.box, last.full)
	}
}
