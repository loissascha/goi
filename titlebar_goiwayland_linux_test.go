//go:build goiwayland && !sdl3

package goi

import (
	"testing"

	"github.com/loissascha/goi/internal/window"
)

func TestTitleBarCaptureAndCustomLayout(t *testing.T) {
	style := DefaultTitleBar(Dark())
	style.Left = []WindowButton{CloseButton}
	style.Right = []WindowButton{MaximizeButton, MinimizeButton}
	b, h, err := newTitleBar(Options{Scale: 2, TitleBar: &style}, Dark())
	if err != nil || h != 80 {
		t.Fatalf("height %d: %v", h, err)
	}
	s := &windowState{}
	f := window.Frame{Width: 800, Height: 640, BarHeight: 80}
	b.layout(400, 40, s.window)
	if b.count != 2 || b.buttons[1].Button != MinimizeButton {
		t.Fatal("maximize visible on fixed window")
	}
	send := func(kind window.Kind, x, y float32) bool {
		t.Helper()
		handled, closed, err := b.input(window.Event{Kind: kind, X: x * 2, Y: y * 2}, f, s, 2)
		if err != nil || !handled {
			t.Fatalf("chrome leaked into content: %v", err)
		}
		return closed
	}
	send(window.Motion, 24, 20)
	send(window.Press, 0, 0)
	send(window.Motion, 150, 90)
	if send(window.Release, 0, 0) {
		t.Fatal("release outside activated close")
	}
	send(window.Motion, 24, 20)
	send(window.Press, 0, 0)
	if !send(window.Release, 0, 0) {
		t.Fatal("custom close button missed")
	}
	s.capture = "slider"
	if handled, _, _ := b.input(window.Event{Kind: window.Release}, f, s, 2); handled {
		t.Fatal("stole captured widget release")
	}
}

func TestTitleBarClipAndResize(t *testing.T) {
	style := DefaultTitleBar(Dark())
	style.DrawBar = func(c TitleBarContext) error {
		c.Renderer.SetDrawColor(255, 0, 0, 255)
		return c.Renderer.RenderFillRect(&Rect{W: 500, H: 500})
	}
	b, _, err := newTitleBar(Options{Scale: 1, TitleBar: &style}, Dark())
	if err != nil {
		t.Fatal(err)
	}
	s := &windowState{window: WindowState{Resizable: true}}
	b.layout(250, 40, s.window)
	b.x, b.y, b.inside = 249, 99, true
	if b.resizeEdge(100, s.window) != window.Bottom|window.Right {
		t.Fatal("missed bottom-right")
	}
	s.window.Maximized = true
	if b.resizeEdge(100, s.window) != 0 {
		t.Fatal("maximized resize")
	}
	r := &Renderer{}
	r.atlas.reset()
	r.begin(500, 120, 2)
	r.SetDrawColor(0, 255, 0, 255)
	r.RenderFillRect(&Rect{W: 250, H: 60})
	if err := b.paint(r, s, 80); err != nil {
		t.Fatal(err)
	}
	r.rasterize()
	if r.pixels.RGBAAt(10, 79).R != 255 || r.pixels.RGBAAt(10, 80).G != 255 || r.pixels.RGBAAt(10, 199).G != 255 {
		t.Fatal("chrome and content overlapped at 2x")
	}
}
