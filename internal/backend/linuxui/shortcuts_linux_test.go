//go:build !android && !sdl3 && !gogpu

package linuxui

import (
	"github.com/loissascha/goi/internal/backend"
	"testing"
)

func TestClipboardModifiers(t *testing.T) {
	var edits, commands int
	in := backend.Input{Key: func(k backend.Key, _ bool) {
		if k != backend.KeyCut {
			t.Fatal(k)
		}
		edits++
	}, Shortcut: func(r rune, m backend.Modifiers) { commands++ }}
	for _, e := range []Event{{Ctrl: true}, {Ctrl: true, Alt: true}, {Ctrl: true, Shift: true}, {Ctrl: true, Repeat: true}, {Super: true}} {
		e.Kind, e.Sym = Key, 'x'
		Deliver(&in, e, 1, 100)
	}
	if edits != 1 || commands != 4 {
		t.Fatal(edits, commands)
	}
}
