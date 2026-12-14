//go:build !sdl3 && !goiwayland && !(darwin && goicocoa)

package goi

import (
	"image"
	"image/color"
	"runtime"
	"testing"

	gc "github.com/gogpu/gpucontext"
)

func TestNativeIconFitsX11Request(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("X11 only")
	}
	src := image.NewRGBA(image.Rect(20, 30, 276, 286))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	got := nativeIcon(src)
	b := got.Bounds()
	if 8+b.Dx()*b.Dy() > 65535 || b.Empty() || b.Dx() != b.Dy() {
		t.Fatalf("invalid X11 icon bounds: %v", b)
	}
	if got.At(b.Min.X, b.Min.Y) != (color.RGBA{255, 255, 255, 255}) {
		t.Fatal("lost the image origin while scaling")
	}
}

type testEvents []gc.InputEvent

func (*testEvents) Size() (int, int)               { return 400, 200 }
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
	r.atlas.reset()
	draw := func() {
		r.begin(400, 200, 1)
		if _, _, err := s.draw(r, 400, 200, 1); err != nil {
			t.Fatal(err)
		}
	}
	update := func(events ...gc.InputEvent) {
		q := testEvents(events)
		s.events(&q, 1)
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

func TestResponsiveColumnsKeepFocusAndScrollExtent(t *testing.T) {
	cache, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.close()
	var text string
	s := windowState{cache: cache, theme: Dark(), frame: func(ui *UI) {
		left, right := ui, ui
		if ui.Width > 300 {
			cols := ui.Columns(2)
			left, right = cols[0], cols[1]
		}
		left.Label("Name")
		right.TextField("name", "", &text)
		right.Label("Details")
	}}
	r := &Renderer{}
	r.atlas.reset()
	draw := func(width int) {
		r.begin(width, 100, 1)
		if _, _, err := s.draw(r, float32(width), 100, 1); err != nil {
			t.Fatal(err)
		}
	}
	draw(400)
	// No footer: the frame itself must finish the open columns for scrolling.
	if s.limit != 24 {
		t.Fatalf("scroll limit %v, want 24", s.limit)
	}
	s.button(225, 35, true)
	s.button(225, 35, false)
	draw(250)
	s.send(s.focus, action{text: "a"})
	draw(400)
	if s.focus != "name" || text != "a" {
		t.Fatalf("focus=%q text=%q", s.focus, text)
	}
}
