package goi

import (
	"unicode"

	"github.com/loissascha/goi/desktop"
	"github.com/loissascha/goi/internal/backend"
)

type Modifiers = backend.Modifiers

const (
	ModNone  Modifiers = 0
	ModShift           = backend.Shift
	ModCtrl            = backend.Control
	ModAlt             = backend.Alt
	ModSuper           = backend.Super
)

type Shortcut = desktop.Shortcut

type keyPress struct {
	Shortcut
	target string
}

func (s *windowState) keyPress(key rune, mods Modifiers) {
	if !unicode.IsGraphic(key) || key == ' ' || s.popup != nil {
		return
	}
	key = unicode.ToUpper(key)
	if s.editing() {
		if mods == ModShortcut && (key == 'Z' || key == 'Y') || mods == ModShortcut|ModShift && key == 'Z' {
			redo := key == 'Y' || mods.Shift()
			s.send(s.focus, action{undo: !redo, redo: redo})
			return
		}
		if mods&ModShortcut == 0 || mods&ModAlt != 0 {
			return
		}
		switch key {
		case 'A', 'C', 'V', 'X', 'Z', 'Y':
			return
		}
	}
	if s.panel == nil {
		s.queueShortcut(key, mods)
	}
}

func (s *windowState) queueShortcut(key rune, mods Modifiers) {
	k := Shortcut{Key: key, Mods: mods}
	id := ""
	if s.focus != "" && s.bindings[keyPress{k, s.focus}] {
		id = s.focus
	}
	s.shortcuts = append(s.shortcuts, keyPress{k, id})
}

// Shortcut consumes one matching non-repeating key press. Use a logical
// character, e.g. ui.Shortcut(goi.ModShortcut, 'S'), or KeySpace/KeyEscape.
// Focused controls have first use of Space and Escape. Modifiers match exactly.
func (u *UI) Shortcut(mods Modifiers, key rune) bool {
	return u.consumeShortcut("", mods, key)
}

// LocalShortcut binds a shortcut to a focused widget. Declare it every frame
// alongside the widget. Local bindings take precedence over window bindings.
func (u *UI) LocalShortcut(id string, mods Modifiers, key rune) bool {
	return u.consumeShortcut(u.widgetID(id), mods, key)
}

func (u *UI) consumeShortcut(id string, mods Modifiers, key rune) bool {
	if !u.valid() || !u.canFocus() || u.input.popup != nil || key == 0 {
		return false
	}
	want := keyPress{Shortcut{Key: unicode.ToUpper(key), Mods: mods}, id}
	// Cocoa needs to know whether Command-W belongs to the document or
	// the native window before AppKit dispatches its menu equivalent.
	if id != "" || want.Key == 'W' && mods == ModShortcut {
		if u.input.nextBindings == nil {
			u.input.nextBindings = make(map[keyPress]bool)
		}
		u.input.nextBindings[want] = true
	}
	for j, ev := range u.input.shortcuts {
		if ev == want {
			u.input.shortcuts[j] = keyPress{}
			return true
		}
	}
	return false
}

func (u *UI) menuShortcuts(items []MenuItem) {
	for _, item := range items {
		if item.Disabled || item.Separator {
			continue
		}
		if item.Shortcut.Key != 0 && u.Shortcut(item.Shortcut.Mods, item.Shortcut.Key) {
			runMenuItem(item)
		}
		u.menuShortcuts(item.Submenu)
	}
}
