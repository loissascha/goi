//go:build !sdl3

package goi

import (
	"fmt"
	"testing"
)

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
	in.DPad(keyRight, 300)
	draw()
	if level != 1 || s.focus != "level" {
		t.Fatal(level, s.focus)
	}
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
