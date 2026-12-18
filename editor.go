package goi

import (
	"strings"
	"unicode/utf8"
)

// TextEditor keeps the selection of a custom text widget. Positions are
// UTF-8 byte offsets. The application owns the text, layout and painting.
type TextEditor struct {
	Anchor, Cursor      int
	Multiline, ReadOnly bool
	MaxLength           int
	// HitTest maps widget-local pointer positions to byte offsets.
	// Leave nil to handle the selection yourself.
	HitTest func(text string, x, y float32) int
}

func (e *TextEditor) Select(anchor, cursor int) { e.Anchor, e.Cursor = anchor, cursor }
func (e TextEditor) Selection() (int, int)      { return min(e.Anchor, e.Cursor), max(e.Anchor, e.Cursor) }
func (e TextEditor) SelectedText(text string) string {
	s := selection{anchor: e.Anchor, cursor: e.Cursor}
	s.clamp(text)
	return text[min(s.anchor, s.cursor):max(s.anchor, s.cursor)]
}

// TextIndexAt finds the nearest UTF-8 insertion boundary on one line.
// x is relative to the start of the rendered text, in logical units.
func (u *UI) TextIndexAt(line string, x float32, style ...LabelStyle) int {
	if !u.canDraw() {
		return 0
	}
	body := *u
	body.Theme.FontSize = positive(styled(u.styles().Label, style).FontSize, u.Theme.FontSize)
	return body.typeface().indexAt(line, x, u.scale)
}

// EditText attaches committed text input, selection and clipboard editing
// to an already declared Widget. Call once each frame before painting text.
func (u *UI) EditText(id string, value *string, editor *TextEditor) bool {
	if !u.valid() || !u.canFocus() {
		return false
	}
	id = u.widgetID(id)
	for j := len(u.targets) - 1; j >= 0; j-- {
		t := &u.targets[j]
		if t.id != id || !t.custom {
			continue
		}
		t.edit = true
		old := *value
		s := selection{anchor: editor.Anchor, cursor: editor.Cursor}
		s.clamp(old)
		u.input.history(id, *value, editor.ReadOnly)
		for _, a := range u.input.actions[id] {
			if u.input.restore(id, value, &s, a, editor.ReadOnly) {
				continue
			}
			snapshot := editSnapshot{*value, s}
			switch {
			case a.drag:
				if editor.HitTest == nil {
					continue
				}
				s.cursor = editor.HitTest(*value, a.x-t.full.X, a.y-t.full.Y)
				s.clamp(*value)
				if a.press && !a.mods.Shift() {
					s.anchor = s.cursor
				}
			case editor.Multiline && (a.key == keyHome || a.key == keyEnd || a.key == keyUp || a.key == keyDown):
				s.moveLine(*value, a)
			default:
				if a.key == keyEnter && editor.Multiline {
					a.text = "\n"
				}
				s.fieldEdit(value, a, u.input.copyText, editor.Multiline, editor.ReadOnly, editor.MaxLength)
				u.input.record(id, snapshot, *value, s, a, editor.ReadOnly)
			}
		}
		editor.Select(s.anchor, s.cursor)
		if u.input.focus == id {
			u.input.editor, u.input.selection = id, s
		}
		changed := old != *value
		u.markChanged(id, changed)
		return changed
	}
	return false
}

func (s *selection) moveLine(text string, a action) {
	start := strings.LastIndexByte(text[:s.cursor], '\n') + 1
	line, _, _ := strings.Cut(text[s.cursor:], "\n")
	end := s.cursor + len(line)
	switch a.key {
	case keyHome:
		s.cursor = start
	case keyEnd:
		s.cursor = end
	default:
		col := utf8.RuneCountInString(text[start:s.cursor])
		if a.key == keyUp {
			if start == 0 {
				return
			}
			start = strings.LastIndexByte(text[:start-1], '\n') + 1
		} else {
			if end == len(text) {
				return
			}
			start = end + 1
		}
		s.cursor = start
		for ; col > 0 && s.cursor < len(text) && text[s.cursor] != '\n'; col-- {
			_, n := utf8.DecodeRuneInString(text[s.cursor:])
			s.cursor += n
		}
	}
	if !a.shift {
		s.anchor = s.cursor
	}
}
