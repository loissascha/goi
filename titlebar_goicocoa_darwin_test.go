//go:build goicocoa && !sdl3

package goi

import (
	"testing"

	"github.com/loissascha/goi/internal/cocoa"
)

func TestCocoaTitleBarCapture(t *testing.T) {
	style := DefaultTitleBar(Dark())
	style.Left = []WindowButton{CloseButton}
	style.Right = []WindowButton{MaximizeButton, MinimizeButton}
	b, h, err := newTitleBar(Options{Scale: 2, TitleBar: &style}, Dark())
	if err != nil {
		t.Fatal(err)
	}
	s := &windowState{}
	opts := cocoa.Options{Width: 800, Height: 500, MinHeight: 200, MaxHeight: 700}
	b.configure(&opts, h, 2, s.window)
	if h != 80 || opts.Height != 580 || opts.MinHeight != 280 || opts.MaxHeight != 780 {
		t.Fatal("bar must be outside content size limits")
	}
	if b.count != 2 || opts.DragArea(48, 40) || !opts.DragArea(160, 40) || opts.DragArea(160, 81) {
		t.Fatal("incorrect drag areas for a fixed-size window")
	}
	send := func(kind int, x, y float32) bool {
		t.Helper()
		handled, closed, err := b.input(cocoa.Event{Kind: kind, X: x, Y: y}, s, 2)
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
	s.capture = "slider"
	if handled, _, _ := b.input(cocoa.Event{Kind: cocoa.Up, X: 48, Y: 40}, s, 2); handled {
		t.Fatal("stole content capture")
	}
	s.capture = ""
	b.layout(400, 0, s.window)
	if handled, _, _ := b.input(cocoa.Event{Kind: cocoa.Down, X: 48, Y: 40}, s, 2); handled {
		t.Fatal("fullscreen title bar intercepted content")
	}
}

func TestCocoaTitleBarCursorClip(t *testing.T) {
	b := titleBar{style: DefaultTitleBar(Dark())}
	s := &windowState{}
	b.layout(250, 40, s.window)
	cursors := cocoaCursors(nil, []target{{box: Rect{Y: -10, W: 40, H: 30}, edit: true}}, 1, 40, &b)
	if text := cursors[len(cursors)-1]; text.Shape != cocoa.Text || text.Y != 40 || text.H != 20 {
		t.Fatalf("scrolled cursor overlaps title bar: %+v", text)
	}
}
