package goi

import (
	"unicode"

	"github.com/loissascha/goi/internal/backend"
)

// Printable keys use runes, e.g. 'B'. Letters match case-insensitively.
const (
	KeySpace     = backend.Space
	KeyEscape    = backend.Escape
	KeyEnter     = backend.Enter
	KeyLeft      = backend.Left
	KeyRight     = backend.Right
	KeyUp        = backend.Up
	KeyDown      = backend.Down
	KeyBackspace = backend.Backspace
	KeyDelete    = backend.Delete
	KeyHome      = backend.Home
	KeyEnd       = backend.End
	KeyTab       = backend.Tab
)

type KeyEvent struct {
	Key          rune
	Down, Repeat bool
	Modifiers    Modifiers
}

type keyboardState struct {
	repeatActivation bool
	held             map[uint32]rune
	keyEvents        []KeyEvent
}

func (i *keyboardState) resetKeyboard() {
	i.repeatActivation = false
	clear(i.held)
	i.keyEvents = i.keyEvents[:0]
}

func (s *windowState) keyState(code uint32, key rune, down, repeat bool) {
	s.activity++
	prev, held := s.held[code]
	s.repeatActivation = down && (held || repeat)
	if !down {
		delete(s.held, code)
	}
	// Modified Tab is tracked even on backends which omit the Tab callback
	// for shortcuts. Keep ordinary focus traversal separate.
	if down && key == KeyTab {
		if id := s.documentCycle(); id != "" {
			if !repeat {
				k := keyRight
				if s.mods.Shift() {
					k = keyLeft
				}
				s.send(id, action{key: k})
			}
			return
		}
	}
	if s.popup != nil || s.panel != nil || s.editing() {
		return
	}
	if held {
		key = prev
		repeat = down
	} else if !down || repeat || key == 0 || key > 0 && !unicode.IsPrint(key) {
		return
	} else {
		key = unicode.ToUpper(key)
		if s.held == nil {
			s.held = make(map[uint32]rune)
		}
		s.held[code] = key
		if key == KeySpace || key == KeyEscape {
			owned := key == KeyEscape && (s.modalID != "" || s.capture != "")
			if key == KeySpace {
				for _, t := range s.targets {
					if t.id == s.focus {
						owned = t.rangeSlider || !t.slider && !t.canvas.UseSpace
						break
					}
				}
			}
			if !owned {
				s.queueShortcut(key, s.mods)
			}
		}
	}
	s.keyEvents = append(s.keyEvents, KeyEvent{key, down, repeat, s.mods})
}

// Modifiers reports current modifiers. Use WidgetState.ClickModifiers for clicks.
func (u *UI) Modifiers() Modifiers {
	if !u.valid() || !u.canFocus() {
		return 0
	}
	return u.input.mods
}

func (u *UI) keyboardAvailable() bool {
	if !u.valid() || !u.canFocus() || u.input.popup != nil {
		return false
	}
	if u.window != nil && u.window.editing() {
		return false
	}
	for _, t := range u.targets {
		if t.id == u.input.focus && t.edit {
			return false
		}
	}
	return true
}

// KeyEvents borrows ordered transitions for this frame. Text editors and
// popups own keyboard input while active. Use EditText for committed text.
func (u *UI) KeyEvents() []KeyEvent {
	if !u.keyboardAvailable() {
		return nil
	}
	return u.input.keyEvents
}

func (u *UI) KeyDown(key rune) bool {
	if !u.keyboardAvailable() {
		return false
	}
	key = unicode.ToUpper(key)
	for _, k := range u.input.held {
		if k == key {
			return true
		}
	}
	return false
}

func (u *UI) KeyPressed(key rune) bool  { return u.keyTransition(key, true) }
func (u *UI) KeyReleased(key rune) bool { return u.keyTransition(key, false) }
func (u *UI) keyTransition(key rune, down bool) bool {
	key = unicode.ToUpper(key)
	for _, e := range u.KeyEvents() {
		if e.Key == key && e.Down == down && !e.Repeat {
			return true
		}
	}
	return false
}
