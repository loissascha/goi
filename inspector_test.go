//go:build !sdl3

package goi

import "testing"

func TestInspector(t *testing.T) {
	var i Inspector
	var clicked bool
	enabled := true
	s, draw := widgetFrames(t, func(u *UI) {
		if enabled {
			u.Inspect(&i)
		}
		u.Scope("form", func(v *UI) {
			clicked = v.Button("apply", "Apply")
		})
		u.Disabled(true, func(v *UI) { v.Button("locked", "Locked") })
		u.ScrollArea("scroll", 20, nil, func(v *UI) { v.Button("partial", "Partial") })
	})
	s.x, s.y = 25, 70
	draw()
	if i.ID != "locked" || !i.Disabled || i.HitID != "" || i.Clipped || len(s.targets) != 2 {
		t.Fatal(i, s.targets)
	}
	s.y = 115
	draw()
	if i.ID != "partial" || i.HitID != i.ID || !i.Clipped || i.Disabled || i.Bounds.H != 38 || i.Visible.H != 20 {
		t.Fatal(i)
	}
	i.FollowFocus = true
	s.tab(false, 300)
	s.send(s.focus, action{key: keyEnter})
	draw()
	if !clicked || i.ID != scopeKey("form")+":apply" || i.FocusID != i.ID || i.HitID != "partial" || i.Clipped {
		t.Fatal(i, clicked)
	}
	i.FollowFocus = false
	s.y = 135 // inside full bounds, below the scroll clip
	draw()
	if i.ID != "" || i.HitID != "" || i.Visible != (Rect{}) {
		t.Fatal(i)
	}
	enabled = false
	s.y = 25
	draw()
	if i.ID != "" {
		t.Fatal("inspection persisted without opt-in")
	}
}

func TestInspectorModal(t *testing.T) {
	var i Inspector
	open := true
	s, draw := widgetFrames(t, func(u *UI) {
		u.Inspect(&i)
		u.Disabled(true, func(v *UI) { v.Button("behind", "Behind") })
		u.Modal("dialog", &open, ModalOptions{Width: 250, Height: 180}, func(m *UI) {
			m.Button("ok", "OK")
			m.Disabled(true, func(v *UI) { v.Button("locked", "Locked") })
		})
	})
	s.x, s.y = 25, 25
	draw()
	if i.ID != "" || i.FocusID != "ok" {
		t.Fatal(i)
	}
	s.x, s.y = 120, 140
	draw()
	if i.ID != "locked" || !i.Disabled || i.HitID != "" {
		t.Fatal(i)
	}
}
