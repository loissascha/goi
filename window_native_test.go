//go:build !sdl3 && (gogpu || (!linux && !darwin && !windows && !js) || android || ios)

package goi

import (
	"testing"

	gc "github.com/gogpu/gpucontext"
	native "github.com/loissascha/goi/internal/backend/gogpu"
)

type testEvents []gc.InputEvent

func (*testEvents) Size() (int, int) { return 400, 200 }

func (*testEvents) ClipboardRead() (string, error) { return "", nil }

func (q *testEvents) PollInputEvent() (gc.InputEvent, bool) {
	if len(*q) == 0 {
		return nil, false
	}
	ev := (*q)[0]
	*q = (*q)[1:]
	return ev, true
}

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
	update := func(events ...gc.InputEvent) {
		q := testEvents(events)
		if native.Events(&in, &q, 1) != (len(events) > 0) {
			t.Fatal("wrong input redraw signal")
		}
	}
	draw() // Establish the hit targets.
	// On Wayland, the compositor can withhold the next frame callback
	// while the platform continues to deliver input updates.
	update(gc.PointerEvent{Type: gc.PointerDown, X: 40, Y: 35}, gc.PointerEvent{Type: gc.PointerUp, X: 40, Y: 35})
	update(gc.CharEvent{Char: 'a'}, gc.CharEvent{Char: 'b'})
	update(gc.KeyEvent{Key: gc.KeyLeft, Pressed: true}, gc.CharEvent{Char: 'x'})
	update(gc.PointerEvent{Type: gc.PointerDown, X: 40, Y: 80})
	update(gc.PointerEvent{Type: gc.PointerUp, X: 40, Y: 80})
	update()
	draw()
	if text != "axb" || !checked {
		t.Fatalf("missed input: text=%q checked=%v", text, checked)
	}
	update()
	draw()
	if text != "axb" || !checked {
		t.Fatalf("replayed input: text=%q checked=%v", text, checked)
	}
}
