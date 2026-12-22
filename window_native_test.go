//go:build !sdl3

package goi

import "testing"

func TestNativeInputSurvivesSkippedDraws(t *testing.T) {
	cache, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.close()
	var text string
	var checked bool
	s := windowState{cache: cache, theme: Dark(), frame: func(u *UI) {
		u.TextField("edit", "", &text)
		u.Checkbox("check", "Check", &checked)
	}}
	r := &Renderer{}
	r.commands.ResetAtlas()
	draw := func() {
		r.commands.Begin(400, 200, 1)
		if _, _, err := s.draw(r, 400, 200, 1); err != nil {
			t.Fatal(err)
		}
	}
	in := s.backendInput()
	draw() // Establish the hit targets.
	// On Wayland, the compositor can withhold the next frame callback
	// while the platform continues to deliver input updates.
	in.Button(40, 35, true)
	in.Button(40, 35, false)
	in.Text("a")
	in.Text("b")
	in.Key(keyLeft, false)
	in.Text("x")
	in.Button(40, 80, true)
	in.Button(40, 80, false)
	draw()
	if text != "axb" || !checked {
		t.Fatalf("missed input: text=%q checked=%v", text, checked)
	}
	draw()
	if text != "axb" || !checked {
		t.Fatalf("replayed input: text=%q checked=%v", text, checked)
	}
}
