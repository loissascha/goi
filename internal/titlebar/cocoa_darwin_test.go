//go:build !ios && !sdl3 && !gogpu

package titlebar

import (
	"testing"

	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/backend/cocoa"
)

func TestCocoaTitleBarCapture(t *testing.T) {
	b, h, err := New(Style{Height: 40, Padding: 8, ButtonWidth: 32, ButtonHeight: 28, ButtonGap: 4, Left: []Button{CloseButton}, Right: []Button{MaximizeButton, MinimizeButton}}, 2, 500)
	if err != nil {
		t.Fatal(err)
	}
	captured := false
	opts := cocoa.Options{Width: 800, Height: 500, MinHeight: 200, MaxHeight: 700}
	b.Configure(&opts, h, 2, false, false)
	if h != 80 || opts.Height != 580 || opts.MinHeight != 280 || opts.MaxHeight != 780 {
		t.Fatal("bar must be outside content size limits")
	}
	if b.Count != 2 || opts.DragArea(48, 40) || !opts.DragArea(160, 40) || opts.DragArea(160, 81) {
		t.Fatal("incorrect drag areas for a fixed-size window")
	}
	send := func(kind int, x, y float32) bool {
		t.Helper()
		handled, closed, err := b.Input(cocoa.Event{Kind: kind, X: x, Y: y}, backend.Driver{}, captured, 2)
		if !handled || err != nil {
			t.Fatalf("unhandled title-bar gesture: %v", err)
		}
		return closed
	}
	send(cocoa.Down, 48, 40)
	send(cocoa.Drag, 48, 140)
	if send(cocoa.Up, 48, 140) {
		t.Fatal("closed after release outside button")
	}
	send(cocoa.Down, 48, 40)
	if !send(cocoa.Up, 48, 40) {
		t.Fatal("missed scaled close button")
	}
	captured = true
	if handled, _, _ := b.Input(cocoa.Event{Kind: cocoa.Up, X: 48, Y: 40}, backend.Driver{}, captured, 2); handled {
		t.Fatal("stole content capture")
	}
	captured = false
	b.Layout(400, 0, false, false)
	if handled, _, _ := b.Input(cocoa.Event{Kind: cocoa.Down, X: 48, Y: 40}, backend.Driver{}, captured, 2); handled {
		t.Fatal("fullscreen title bar intercepted content")
	}
}
