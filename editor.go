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

// Find selects the next exact match, wrapping once. A failed search leaves
// the selection unchanged. Backward searches start before the selection.
func (e *TextEditor) Find(text, query string, backward bool) bool {
	if query == "" || !utf8.ValidString(query) {
		return false
	}
	lo, hi := e.Selection()
	lo = max(0, min(lo, len(text)))
	hi = max(0, min(hi, len(text)))
	var j int
	if backward {
		j = strings.LastIndex(text[:lo], query)
		if j < 0 {
			j = strings.LastIndex(text, query)
		}
	} else {
		j = strings.Index(text[hi:], query)
		if j < 0 {
			j = strings.Index(text, query)
		} else {
			j += hi
		}
	}
	if j < 0 {
		return false
	}
	e.Select(j, j+len(query))
	return true
}

func (i *input) fieldSelection(id, text string, editor *TextEditor) (selection, bool) {
	s := selection{anchor: len(text), cursor: len(text)}
	if i.editor == id {
		s = i.selection
	}
	old := s
	if editor != nil {
		s.anchor, s.cursor = editor.Anchor, editor.Cursor
	}
	s.clamp(text)
	return s, s != old
}

// Indent complete logical lines, excluding a selection's trailing newline.
// Preserve selection direction and make the operation one history entry.
func (s *selection) indent(value *string, spaces, limit int, reverse bool) {
	if spaces <= 0 {
		return
	}
	pad := strings.Repeat(" ", min(spaces, 32))
	text := *value
	lo, hi := min(s.anchor, s.cursor), max(s.anchor, s.cursor)
	if lo == hi && !reverse {
		s.fieldEdit(value, action{text: pad}, nil, true, false, limit)
		return
	}
	start := strings.LastIndexByte(text[:lo], '\n') + 1
	end := hi
	if end > lo && text[end-1] == '\n' {
		end--
	}
	line, _, _ := strings.Cut(text[end:], "\n")
	end += len(line)
	var out strings.Builder
	anchor, cursor := s.anchor, s.cursor
	for at := start; ; {
		row, _, more := strings.Cut(text[at:end], "\n")
		delta := len(pad)
		if reverse {
			n := min(len(pad), len(row)-len(strings.TrimLeft(row, " ")))
			if strings.HasPrefix(row, "\t") {
				n = 1
			}
			delta = -n
			row = row[n:]
		} else {
			out.WriteString(pad)
		}
		out.WriteString(row)
		adjust := func(pos int) int {
			if pos < at {
				return 0
			}
			return max(at-pos, delta)
		}
		anchor += adjust(s.anchor)
		cursor += adjust(s.cursor)
		if !more {
			break
		}
		out.WriteByte('\n')
		at += strings.IndexByte(text[at:end], '\n') + 1
	}
	next := text[:start] + out.String() + text[end:]
	if !reverse && limit > 0 && utf8.RuneCountInString(next) > limit {
		return
	}
	*value = next
	s.anchor, s.cursor = anchor, cursor
}
func (e TextEditor) Selection() (int, int) { return min(e.Anchor, e.Cursor), max(e.Anchor, e.Cursor) }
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
				hit := selection{cursor: editor.HitTest(*value, a.x-t.full.X, a.y-t.full.Y)}
				hit.clamp(*value)
				u.input.selectAt(id, &s, *value, hit.cursor, a, false)
			case editor.Multiline && (a.key == keyHome || a.key == keyEnd || a.key == keyUp || a.key == keyDown):
				s.moveLine(*value, a)
			case (a.key == keyLeft || a.key == keyRight) && s.moveInParagraph(u.typeface(), *value, a):
			default:
				if a.key == keyEnter && editor.Multiline {
					a.text = "\n"
				}
				s.fieldEdit(value, a, u.input.copyText, editor.Multiline, editor.ReadOnly, editor.MaxLength)
				u.input.record(id, snapshot, *value, s, a, editor.ReadOnly)
			}
		}
		editor.Select(s.anchor, s.cursor)
		if u.semantics != nil {
			if node := u.semantics.find(id); node != nil {
				node.Role = "text"
				if editor.Multiline {
					node.Role = "textarea"
				}
				node.ReadOnly, node.Value = editor.ReadOnly, *value
				node.Anchor, node.Cursor = s.anchor, s.cursor
			}
		}
		if u.input.focus == id {
			u.input.editor, u.input.selection = id, s
		}
		changed := old != *value
		u.markChanged(id, changed)
		return changed
	}
	return false
}

func (s *selection) moveInParagraph(face *textCache, text string, e action) bool {
	start := strings.LastIndexByte(text[:s.cursor], '\n') + 1
	line, _, _ := strings.Cut(text[start:], "\n")
	return s.moveShaped(face.shaped(line), start, start+len(line), e, text)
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
		_, col := clusterColumn(text[start:s.cursor], -1)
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
		line, _, _ := strings.Cut(text[start:], "\n")
		at, _ := clusterColumn(line, col)
		s.cursor = start + at
	}
	if !a.shift {
		s.anchor = s.cursor
	}
}
