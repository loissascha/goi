//go:build goicocoa && !sdl3

package goi

import (
	"testing"

	"github.com/loissascha/goi/internal/backend/cocoa"
)

func TestCocoaEditing(t *testing.T) {
	var s windowState
	s.focus = "field"
	text := "naïve, cafe\u0301 世界"
	var cursor selection
	in := s.backendInput()
	press := func(chars string, command, option, shift bool) {
		cocoa.Deliver(&in, cocoa.Event{Kind: cocoa.Key, Text: chars, Command: command, Option: option, Shift: shift}, 1, 100)
		for _, a := range s.actions[s.focus] {
			cursor.apply(&text, a, nil)
		}
		clear(s.actions)
	}
	press("\uf703", true, false, false)
	press("\uf702", false, true, true)
	if text[cursor.cursor:cursor.anchor] != "世界" {
		t.Fatal("word selection", cursor)
	}
	press("\x7f", false, true, false)
	if text != "naïve, cafe\u0301 " {
		t.Fatal("selection deletion", text)
	}
	press("\x7f", false, true, false)
	if text != "naïve, " {
		t.Fatal("word deletion", text)
	}
	press("\uf702", true, false, false)
	press("\uf703", false, true, true)
	press("ø", false, true, false)
	if text != "ø, " {
		t.Fatal("option character", text)
	}
	press("\x7f", true, false, false)
	if text != ", " {
		t.Fatal("delete to start", text)
	}
}

func BenchmarkCocoaFrame(b *testing.B) { benchmarkIncrementalFrame(b) }

func TestCocoaLeaveBlurAndPaste(t *testing.T) {
	var s windowState
	s.targets = []target{{id: "field", edit: true}, {id: "other", edit: true}}
	s.focus, s.capture = "field", "field"
	in := s.backendInput()
	cocoa.Deliver(&in, cocoa.Event{Kind: cocoa.Leave}, 1, 100)
	if s.x >= 0 || s.y >= 0 || s.capture != "field" {
		t.Fatal("leave lost drag or retained hover")
	}
	cocoa.Deliver(&in, cocoa.Event{Kind: cocoa.Blur}, 1, 100)
	if s.focus != "" || s.capture != "" {
		t.Fatal("blur kept focus or capture")
	}
	s.focus = "other"
	cocoa.Deliver(&in, cocoa.Event{Kind: cocoa.Paste, Target: "field", Text: "wrong"}, 1, 100)
	cocoa.Deliver(&in, cocoa.Event{Kind: cocoa.Paste, Target: "other", Text: "right"}, 1, 100)
	if len(s.actions["field"]) != 0 || len(s.actions["other"]) != 1 || s.actions["other"][0].text != "right" {
		t.Fatal(s.actions)
	}
}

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
	b.Configure(&opts, h, 2, s.window.Resizable, s.window.Maximized)
	if h != 80 || opts.Height != 580 || opts.MinHeight != 280 || opts.MaxHeight != 780 {
		t.Fatal("bar must be outside content size limits")
	}
	if b.Count != 2 || opts.DragArea(48, 40) || !opts.DragArea(160, 40) || opts.DragArea(160, 81) {
		t.Fatal("incorrect drag areas for a fixed-size window")
	}
	send := func(kind int, x, y float32) bool {
		t.Helper()
		handled, closed, err := b.Input(cocoa.Event{Kind: kind, X: x, Y: y}, s.driver, s.capture != "", 2)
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
	if handled, _, _ := b.Input(cocoa.Event{Kind: cocoa.Up, X: 48, Y: 40}, s.driver, s.capture != "", 2); handled {
		t.Fatal("stole content capture")
	}
	s.capture = ""
	b.Layout(400, 0, s.window.Resizable, s.window.Maximized)
	if handled, _, _ := b.Input(cocoa.Event{Kind: cocoa.Down, X: 48, Y: 40}, s.driver, s.capture != "", 2); handled {
		t.Fatal("fullscreen title bar intercepted content")
	}
}

func TestCocoaTitleBarCursorClip(t *testing.T) {
	b, _, err := newTitleBar(Options{Scale: 1}, Dark())
	if err != nil {
		t.Fatal(err)
	}
	s := &windowState{}
	b.Layout(250, 40, s.window.Resizable, s.window.Maximized)
	cursors := cocoaCursors(nil, []target{{box: Rect{Y: -10, W: 40, H: 30}, edit: true}}, 1, 40, &b)
	if text := cursors[len(cursors)-1]; text.Shape != cocoa.Text || text.Y != 40 || text.H != 20 {
		t.Fatalf("scrolled cursor overlaps title bar: %+v", text)
	}
}
