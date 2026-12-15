package goi

import (
	"sort"
	"strings"
	"unicode/utf8"
)

// A visual line excludes the newline; soft wraps share a byte boundary.
type textLine struct{ start, end int }

func (u *UI) wrap(text string, width float32) []textLine {
	var lines []textLine
	start := 0
	for {
		line, _, more := strings.Cut(text[start:], "\n")
		for len(line) > 0 {
			n := u.font.advanceTo(line, width, u.scale, 1)
			if n == 0 {
				_, n = utf8.DecodeRuneInString(line)
			}
			if n == len(line) {
				break
			}
			if space := strings.LastIndexByte(line[:n], ' '); space >= 0 {
				n = space + 1
			}
			lines = append(lines, textLine{start, start + n})
			start += n
			line = line[n:]
		}
		lines = append(lines, textLine{start, start + len(line)})
		if !more {
			return lines
		}
		start += len(line) + 1
	}
}

// TextArea edits multiline UTF-8 text with soft wrapping. Enter inserts
// a newline. It returns true when the text changes.
func (u *UI) TextArea(id, placeholder string, value *string, height float32) bool {
	b := u.next(max(0, height))
	events := u.control(id, b, true)
	before := *value
	sel := selection{anchor: len(before), cursor: len(before)}
	if u.input.editor == id {
		sel = u.input.selection
		sel.clamp(before)
	}
	h := u.Theme.FontSize + 8
	b.Y += 4
	b.H = max(0, b.H-8)
	v := u.beginView(id, b, nil)
	b = inset(b, 12)
	b.W = max(0, b.W-2)
	lines := u.wrap(before, b.W)
	lineAt := func(pos int) int {
		return sort.Search(len(lines), func(i int) bool { return lines[i].start > pos }) - 1
	}
	index := func(j int, x float32) int {
		j = max(0, min(j, len(lines)-1))
		l := lines[j]
		pos := l.start + u.font.indexAt((*value)[l.start:l.end], x, u.scale)
		if pos == l.end && j+1 < len(lines) && lines[j+1].start == pos {
			_, n := utf8.DecodeLastRuneInString((*value)[l.start:pos])
			pos -= n
		}
		return pos
	}
	width := func(start, end int) float32 { return u.font.width((*value)[start:end], u.scale) }
	for _, e := range events {
		j := lineAt(sel.cursor)
		l := lines[j]
		switch {
		case e.drag:
			sel.cursor = index(int(max(0, e.y-b.Y+v.offset)/h), e.x-b.X)
			if e.press {
				sel.anchor = sel.cursor
			}
		case e.key == keyHome || e.key == keyEnd || e.key == keyUp || e.key == keyDown:
			switch e.key {
			case keyHome:
				sel.cursor = l.start
			case keyEnd:
				sel.cursor = index(j, b.W+h)
			case keyUp:
				if j > 0 {
					sel.cursor = index(j-1, width(l.start, sel.cursor))
				}
			case keyDown:
				if j+1 < len(lines) {
					sel.cursor = index(j+1, width(l.start, sel.cursor))
				}
			}
			if !e.shift {
				sel.anchor = sel.cursor
			}
		default:
			if e.key == keyEnter {
				e.text = "\n"
			}
			old := *value
			sel.edit(value, e, u.input.copyText, true)
			if old != *value {
				lines = u.wrap(*value, b.W)
			}
		}
	}
	v.measure(float32(len(lines)) * h)
	focused := u.input.focus == id
	caret := lineAt(sel.cursor)
	if focused {
		if len(events) > 0 || u.input.editor != id {
			v.reveal(float32(caret)*h, h)
		}
		u.input.editor, u.input.selection = id, sel
	}
	body := *u
	body.view = v
	lo, hi := min(sel.cursor, sel.anchor), max(sel.cursor, sel.anchor)
	for j := int(v.offset / h); j < len(lines); j++ {
		l := lines[j]
		row := Rect{X: b.X, Y: b.Y + float32(j)*h - v.offset, W: b.W, H: h}
		if row.Y >= b.Y+b.H {
			break
		}
		if focused && lo != hi && lo <= l.end && hi > l.start {
			left := width(l.start, max(lo, l.start))
			right := width(l.start, min(hi, l.end))
			if hi > l.end {
				right = b.W
			}
			c := u.Theme.Accent
			c.A = 100
			body.fill(Rect{X: b.X + left, Y: row.Y, W: right - left, H: h}, c)
		}
		if *value == "" {
			body.label(row, placeholder, u.Theme.Muted, 0)
		} else {
			body.label(row, (*value)[l.start:l.end], u.Theme.Text, 0)
		}
		if focused && j == caret {
			body.fill(Rect{X: b.X + min(b.W, width(l.start, sel.cursor)), Y: row.Y + 2, W: 1, H: h - 4}, u.Theme.Accent)
		}
	}
	u.scrollbar(v)
	return before != *value
}
