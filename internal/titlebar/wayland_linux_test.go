//go:build goiwayland && !sdl3

package titlebar

import (
	"testing"

	"github.com/loissascha/goi/internal/backend/wayland"
)

func TestTitleBarResize(t *testing.T) {
	b := Bar{style: Style{ResizeMargin: 5}}
	b.Layout(250, 40, true, false)
	b.x, b.y, b.inside = 249, 99, true
	if b.resizeEdge(100) != wayland.Bottom|wayland.Right {
		t.Fatal("missed bottom-right")
	}
	b.Layout(250, 40, true, true)
	if b.resizeEdge(100) != 0 {
		t.Fatal("maximized resize")
	}
}

func TestTitleBarCaptureAndCustomLayout(t *testing.T) {
	b, h, err := New(Style{Height: 40, Padding: 8, ButtonWidth: 32, ButtonHeight: 28, ButtonGap: 4, Left: []Button{CloseButton}, Right: []Button{MaximizeButton, MinimizeButton}}, 2, 500)
	if err != nil || h != 80 {
		t.Fatalf("height %d: %v", h, err)
	}
	captured := false
	f := wayland.Frame{Width: 800, Height: 640, BarHeight: 80}
	b.Layout(400, 40, false, false)
	if b.Count != 2 || b.Buttons[1].Button != MinimizeButton {
		t.Fatal("maximize visible on fixed window")
	}
	send := func(kind wayland.Kind, x, y float32) bool {
		t.Helper()
		handled, closed, err := b.Input(wayland.Event{Kind: kind, X: x * 2, Y: y * 2}, f, captured, 2)
		if err != nil || !handled {
			t.Fatalf("chrome leaked into content: %v", err)
		}
		return closed
	}
	send(wayland.Motion, 24, 20)
	send(wayland.Press, 0, 0)
	send(wayland.Motion, 150, 90)
	if send(wayland.Release, 0, 0) {
		t.Fatal("release outside activated close")
	}
	send(wayland.Motion, 24, 20)
	send(wayland.Press, 0, 0)
	if !send(wayland.Release, 0, 0) {
		t.Fatal("custom close button missed")
	}
	captured = true
	if handled, _, _ := b.Input(wayland.Event{Kind: wayland.Release}, f, captured, 2); handled {
		t.Fatal("stole captured widget release")
	}
}
