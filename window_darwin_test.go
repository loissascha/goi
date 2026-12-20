//go:build !ios && !sdl3 && !gogpu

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

func TestCocoaMenuAndPastePreserveModifiers(t *testing.T) {
	var s windowState
	s.targets = []target{{id: "field", edit: true}}
	s.focus = "field"
	in := s.backendInput()
	cocoa.Deliver(&in, cocoa.Event{Kind: cocoa.Move, Shift: true}, 1, 100)
	cocoa.Deliver(&in, cocoa.Event{Kind: cocoa.EditMenu, Text: "a"}, 1, 100)
	if s.mods != ModShift || len(s.actions["field"]) != 1 || s.actions["field"][0].key != keySelectAll {
		t.Fatal("menu select all", s.mods, s.actions)
	}
	cocoa.Deliver(&in, cocoa.Event{Kind: cocoa.Paste, Target: "field", Text: "λ"}, 1, 100)
	if s.mods != ModShift || len(s.actions["field"]) != 2 || s.actions["field"][1].text != "λ" {
		t.Fatal("paste", s.mods, s.actions)
	}
}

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
