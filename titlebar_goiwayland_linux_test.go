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

func TestTitleBarResize(t *testing.T) {
	b := titleBar{style: DefaultTitleBar(Dark())}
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
}
