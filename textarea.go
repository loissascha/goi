package goi

import (
	"sort"
	"strconv"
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
		for len(line) > 0 && width >= 0 {
			n := u.typeface().advanceTo(line, width, u.scale, 1)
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
func (u *UI) TextArea(id, placeholder string, value *string, height float32, options ...TextAreaOptions) bool {
	id = u.widgetID(id)
	o := option(options)
	b := u.next(max(0, height))
	s, events := u.field(id, b, o.Style, o.ReadOnly)
	local := *u
	u = &local
	u.Theme.FontSize = positive(s.FontSize, u.Theme.FontSize)
	face := u.typeface()
	before := *value
	sel := selection{anchor: len(before), cursor: len(before)}
	if u.input.editor == id {
		sel = u.input.selection
		sel.clamp(before)
	}
	h := positive(o.LineHeight, u.Theme.FontSize+8)
	b.Y += 4
	b.H = max(0, b.H-8)
	v := u.beginView(id, b, nil)
	b = inset(b, s.Padding)
	b.W = max(0, b.W-max(2, s.CaretWidth))
	content := b
	var lines []textLine
	var numbers []int
	layout := func(text string) {
		b = content
		if o.LineNumbers {
			count := strings.Count(text, "\n") + 1
			space := min(b.W, face.width(strconv.Itoa(count), u.scale)+u.Theme.Gap)
			b.X += space
			b.W -= space
		}
		width := b.W
		if o.NoWrap {
			width = -1
		}
		lines = u.wrap(text, width)
		// Check the full width first so a gutter can't cause its own overflow.
		if extra := v.bar.Width - s.Padding; extra > 0 && v.showScrollbar(float32(len(lines))*h > v.box.H) {
			b.W = max(0, b.W-extra)
			if !o.NoWrap {
				lines = u.wrap(text, b.W)
			}
		}
		if o.LineNumbers {
			numbers = make([]int, len(lines))
			number := 0
			for j, line := range lines {
				if j == 0 || line.start > lines[j-1].end {
					number++
					numbers[j] = number
				}
			}
		}
	}
	layout(before)
	if !o.NoWrap {
		sel.offset = 0
	}
	lineAt := func(pos int) int {
		return sort.Search(len(lines), func(i int) bool { return lines[i].start > pos }) - 1
	}
	index := func(j int, x float32) int {
		j = max(0, min(j, len(lines)-1))
		l := lines[j]
		pos := l.start + face.indexAt((*value)[l.start:l.end], x, u.scale)
		if pos == l.end && j+1 < len(lines) && lines[j+1].start == pos {
			_, n := utf8.DecodeLastRuneInString((*value)[l.start:pos])
			pos -= n
		}
		return pos
	}
	width := func(start, end int) float32 { return face.width((*value)[start:end], u.scale) }
	shift := func(j int) float32 { l := lines[j]; return u.fieldOffset((*value)[l.start:l.end], b, s.Align) }
	u.input.history(id, *value, o.ReadOnly)
	for _, e := range events {
		if u.input.restore(id, value, &sel, e, o.ReadOnly) {
			layout(*value)
			continue
		}
		snapshot := editSnapshot{*value, sel}
		j := lineAt(sel.cursor)
		l := lines[j]
		switch {
		case e.drag:
			line := min(len(lines)-1, int(max(0, e.y-b.Y+v.offset)/h))
			sel.cursor = index(line, e.x-b.X-shift(line)+sel.offset)
			if e.press {
				sel.anchor = sel.cursor
			}
		case e.key == keyHome || e.key == keyEnd || e.key == keyUp || e.key == keyDown:
			switch e.key {
			case keyHome:
				sel.cursor = l.start
			case keyEnd:
				sel.cursor = index(j, b.W+h)
				if o.NoWrap {
					sel.cursor = l.end
				}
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
			sel.fieldEdit(value, e, u.input.copyText, true, o.ReadOnly, o.MaxLength)
			if old != *value {
				u.input.record(id, snapshot, *value, sel, e, o.ReadOnly)
				layout(*value)
			}
		}
	}
	v.measure(float32(len(lines)) * h)
	focused := u.input.focus == id
	caret := lineAt(sel.cursor)
	if focused {
		if o.NoWrap {
			x := width(lines[caret].start, sel.cursor)
			sel.offset = max(0, min(sel.offset, x, width(lines[caret].start, lines[caret].end)-b.W), x-b.W)
		}
		if len(events) > 0 || u.input.editor != id {
			v.reveal(float32(caret)*h, h)
		}
		u.input.editor, u.input.selection = id, sel
	} else {
		sel.offset = 0
	}
	body := *u
	body.view = v
	lo, hi := min(sel.cursor, sel.anchor), max(sel.cursor, sel.anchor)
	for j := int(v.offset / h); j < len(lines); j++ {
		l := lines[j]
		row := Rect{X: b.X, Y: b.Y + float32(j)*h - v.offset, W: b.W, H: h}
		dx := shift(j)
		row.X += dx
		row.W -= dx
		if row.Y >= b.Y+b.H {
			break
		}
		if o.LineNumbers && numbers[j] > 0 {
			body.alignedLabel(Rect{X: content.X, Y: row.Y, W: b.X - content.X - u.Theme.Gap, H: h}, strconv.Itoa(numbers[j]), u.Theme.Muted, AlignRight)
		}
		if focused && lo != hi && lo <= l.end && hi > l.start {
			left := max(0, width(l.start, max(lo, l.start))-sel.offset)
			right := width(l.start, min(hi, l.end)) - sel.offset
			if hi > l.end {
				right = row.W
			}
			body.fill(Rect{X: row.X + left, Y: row.Y, W: min(right, row.W) - left, H: h}, s.Selection)
		}
		if *value == "" {
			body.alignedLabel(Rect{X: b.X, Y: row.Y, W: b.W, H: h}, placeholder, s.Placeholder, s.Align)
		} else {
			body.label(row, (*value)[l.start:l.end], s.Text, sel.offset)
		}
		if focused && j == caret && !o.ReadOnly {
			body.fill(Rect{X: row.X + min(row.W, width(l.start, sel.cursor)-sel.offset), Y: row.Y + 2, W: s.CaretWidth, H: h - 4}, s.Caret)
		}
	}
	u.scrollbar(v)
	return u.markChanged(id, before != *value)
}
