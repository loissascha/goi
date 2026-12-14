//go:build goicocoa && !sdl3

package goi

import (
	"testing"
	"time"

	"github.com/loissascha/goi/internal/cocoa"
)

func TestCocoaEditing(t *testing.T) {
	var s windowState
	s.focus = "field"
	text := "naïve, cafe\u0301 世界"
	var cursor selection
	press := func(chars string, command, option, shift bool) {
		s.cocoaEvent(cocoa.Event{Kind: cocoa.Key, Text: chars, Command: command, Option: option, Shift: shift}, 1, 100)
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
	s.cocoaEvent(cocoa.Event{Kind: cocoa.Leave}, 1, 100)
	if s.x >= 0 || s.y >= 0 || s.capture != "field" {
		t.Fatal("leave lost drag or retained hover")
	}
	s.cocoaEvent(cocoa.Event{Kind: cocoa.Blur}, 1, 100)
	if s.focus != "" || s.capture != "" {
		t.Fatal("blur kept focus or capture")
	}
	s.focus = "other"
	s.cocoaEvent(cocoa.Event{Kind: cocoa.Paste, Target: "field", Text: "wrong"}, 1, 100)
	s.cocoaEvent(cocoa.Event{Kind: cocoa.Paste, Target: "other", Text: "right"}, 1, 100)
	if len(s.actions["field"]) != 0 || len(s.actions["other"]) != 1 || s.actions["other"][0].text != "right" {
		t.Fatal(s.actions)
	}
}

func TestCocoaIdleWake(t *testing.T) {
	c := newCocoaClock(Options{})
	for range 12 {
		c.begin(c.next, false, false)
		c.unchanged()
	}
	if !c.next.After(c.earliest) {
		t.Fatal("static window did not idle")
	}
	now := c.earliest.Add(time.Millisecond)
	if !c.begin(now, true, false) {
		t.Fatal("input waited for idle deadline")
	}
	c.unchanged()
	if c.next != c.earliest {
		t.Fatal("input did not restore active rate")
	}
	c = newCocoaClock(Options{FrameInterval: 20 * time.Millisecond, IdleInterval: time.Second})
	c.begin(now, false, false)
	c.unchanged()
	if c.next.Sub(now) != time.Second || c.begin(now.Add(time.Millisecond), true, false) || c.next.Sub(now) != 20*time.Millisecond {
		t.Fatal("explicit active/idle intervals ignored")
	}
}
