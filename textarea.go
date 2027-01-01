package goi

import (
	ubidi "github.com/go-text/typesetting/bidi"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// A visual line excludes the newline; soft wraps share a byte boundary.
type textLine struct{ start, end int }

// Retain just the last layout for each live area. Wrapping a large unchanged
// document should cost nothing when scrolling or moving the caret.
type areaLayoutKey struct {
	fold                                                   uint64
	text                                                   string
	font                                                   *textCache
	pixels                                                 int
	scale, width, height, lineHeight, gap, gutter, padding float32
	noWrap, numbered                                       bool
}
type areaLayout struct {
	key                    areaLayoutKey
	inset, bodyWidth       float32
	lines                  []textLine
	numbers                []int
	long                   map[int][]lineMark
	simpleStart, simpleEnd int
	preferredX             float32
	vertical               bool
	paragraph              textLine
	runeOffsets            map[int]int
	levels                 []ubidi.Level
	contextLines           map[textLine]*shapedLine
}

func (u *UI) wrap(text string, width float32) []textLine {
	return u.wrapRows(text, width, 0)
}

// A positive limit probes for overflow without wrapping the rest of the document.
func (u *UI) wrapRows(text string, width float32, limit int) []textLine {
	var lines []textLine
	start := 0
	for {
		line, _, more := strings.Cut(text[start:], "\n")
		paragraph := start
		var shaped *shapedLine
		if width >= 0 && line != "" {
			shaped = u.typeface().shaped(line)
		}
		for len(line) > 0 && width >= 0 {
			var n int
			if shaped != nil {
				n = shaped.fit(start-paragraph, width*u.scale)
			} else {
				n = u.typeface().simpleAdvance(line, width, u.scale, 1)
			}
			if n == 0 {
				if shaped != nil {
					n = shaped.firstCluster(start - paragraph)
				} else {
					n = nextCluster(line, 0)
				}
			}
			if n == len(line) {
				break
			}
			if space := strings.LastIndexByte(line[:n], ' '); space >= 0 {
				n = clusterCeil(line, space+1)
			}
			lines = append(lines, textLine{start, start + n})
			if len(lines) == limit {
				return lines
			}
			start += n
			line = line[n:]
		}
		lines = append(lines, textLine{start, start + len(line)})
		if !more || len(lines) == limit {
			return lines
		}
		start += len(line) + 1
	}
}

// TextArea edits multiline UTF-8 text with soft wrapping. Enter inserts
// a newline. It returns true when the text changes.
func (u *UI) TextArea(id, placeholder string, value *string, height float32, options ...TextAreaOptions) bool {
	return u.textArea(id, placeholder, value, height, option(options), nil)
}

func (u *UI) textArea(id, placeholder string, value *string, height float32, o TextAreaOptions, code *CodeEditor) bool {
	id = u.widgetID(id)
	b := u.next(max(0, height))
	node := u.semanticControl(id, "textarea", placeholder, b)
	s, events := u.field(id, b, o.Style, o.ReadOnly)
	local := *u
	u = &local
	u.Theme.FontSize = positive(s.FontSize, u.Theme.FontSize)
	face := u.typeface()
	before := *value
	sel, moved := u.input.fieldSelection(id, before, o.Editor)
	u.readerSelection(id, before, &sel)
	if !o.ReadOnly && !u.disabled && len(u.targets) > 0 && u.targets[len(u.targets)-1].id == id {
		t := &u.targets[len(u.targets)-1]
		t.indent = o.Indent > 0
		t.multiline = true
	}
	h := positive(o.LineHeight, u.Theme.FontSize+8)
	b.Y += 4
	b.H = max(0, b.H-8)
	var scroll *float32
	if o.Scroll != nil {
		scroll = &o.Scroll.Offset.Y
	}
	v := u.beginView(id, b, scroll)
	v.bar.Hidden = v.bar.Hidden || o.HideScrollbar
	b = inset(b, s.Padding)
	b.W = max(0, b.W-max(2, s.CaretWidth))
	content := b
	var lines []textLine
	var numbers []int
	key := areaLayoutKey{font: face, pixels: face.size, scale: u.scale, width: content.W, height: b.H, lineHeight: h, gap: u.Theme.Gap, gutter: v.bar.Width, padding: s.Padding, noWrap: o.NoWrap, numbered: o.LineNumbers}
	if v.bar.Hidden {
		key.gutter = 0
	}
	layout := func(text string) {
		if code != nil {
			key.fold = code.revision + 1
		}
		b = content
		key.text = text
		cached := v.textLayout
		if c := cached; c != nil && c.key == key {
			lines, numbers = c.lines, c.numbers
			b.X += c.inset
			b.W = c.bodyWidth
			v.textLayout = c
			return
		}
		extra := key.gutter - s.Padding
		count := 1
		if o.LineNumbers || extra > 0 {
			count += strings.Count(text, "\n")
		}
		if o.LineNumbers {
			space := min(b.W, face.width(strconv.Itoa(count), u.scale)+u.Theme.Gap)
			if code != nil {
				space = min(b.W, space+16)
			}
			b.X += space
			b.W -= space
		}
		// Logical lines alone can guarantee overflow. Otherwise test the
		// full width first so a scrollbar can't cause its own overflow.
		lines = nil
		bar := extra > 0 && v.showScrollbar(float32(count)*h > v.box.H)
		if !bar && !o.NoWrap && extra > 0 && v.showScrollbar(true) {
			probe := u.wrapRows(text, b.W, int(v.box.H/h)+2)
			bar = float32(len(probe))*h > v.box.H
			if !bar {
				lines = probe
			}
		}
		if bar {
			b.W = max(0, b.W-extra)
		}
		next := &areaLayout{key: key, inset: b.X - content.X, bodyWidth: b.W}
		width := b.W
		if o.NoWrap {
			width = -1
		}
		if lines == nil {
			if code != nil && len(code.folds) > 0 {
				cached = nil
			}
			lines = u.reflow(cached, next, width)
		}
		next.lines = lines
		if o.LineNumbers {
			numbers = resizeNumbers(cached, len(lines))
			number := 0
			for j, line := range lines {
				if j == 0 || line.start > lines[j-1].end {
					number++
					numbers[j] = number
				}
			}
		}
		if code != nil && len(code.folds) > 0 {
			end, number, k := 0, 0, 0
			for j, l := range lines {
				if numbers[j] != 0 {
					number = numbers[j]
				}
				if number <= end {
					continue
				}
				lines[k], numbers[k] = l, numbers[j]
				k++
				if j+1 == len(lines) || numbers[j+1] != 0 {
					end = max(end, code.folds[number])
				}
			}
			lines, numbers = lines[:k], numbers[:k]
			next.lines = lines
		}
		next.numbers = numbers
		v.textLayout = next
	}
	layout(before)
	if !o.NoWrap {
		sel.offset = 0
	}
	lineAt := func(pos int) int {
		return sort.Search(len(lines), func(i int) bool { return lines[i].start > pos }) - 1
	}
	index := func(j int, x, fraction float32) int {
		j = max(0, min(j, len(lines)-1))
		l := lines[j]
		start, offset := v.textLayout.visibleStart(l, x)
		var pos int
		if line := v.textLayout.shaped(l); line != nil {
			pos = l.start + line.hit(x*u.scale, fraction)
		} else {
			pos = start + face.simpleAdvance((*value)[start:l.end], offset, u.scale, fraction)
		}
		if pos == l.end && j+1 < len(lines) && lines[j+1].start == pos {
			pos = l.start + previousCluster((*value)[l.start:pos], pos-l.start)
		}
		return pos
	}
	width := func(start, end int) float32 { return v.textLayout.advance(start, end) }
	caretAt := func(l textLine, at int) float32 {
		if layout := v.textLayout.shaped(l); layout != nil {
			return layout.caret(at-l.start) / u.scale
		}
		return width(l.start, at)
	}
	shift := func(j int) float32 {
		if s.Align != AlignCenter && s.Align != AlignRight {
			return 0
		}
		free := max(0, b.W-width(lines[j].start, lines[j].end)-2)
		if s.Align == AlignCenter {
			free /= 2
		}
		return free
	}
	u.input.history(id, *value, o.ReadOnly)
	for _, e := range events {
		if u.input.restore(id, value, &sel, e, o.ReadOnly) {
			if code != nil {
				code.Extra = nil
				code.UnfoldAll()
			}
			layout(*value)
			continue
		}
		snapshot := editSnapshot{*value, sel}
		if code != nil && !e.drag && (e.key == keyHome || e.key == keyEnd || e.key == keyUp || e.key == keyDown || e.key == keyLeft || e.key == keyRight || e.indent) {
			code.Extra = nil
		}
		j := lineAt(sel.cursor)
		l := lines[j]
		if e.key != keyUp && e.key != keyDown {
			v.textLayout.vertical = false
		}
		switch {
		case (e.key == keyLeft || e.key == keyRight) && sel.moveShaped(v.textLayout.shaped(l), l.start, l.end, e, *value):
		case e.indent:
			if !o.ReadOnly {
				sel.indent(value, o.Indent, o.MaxLength, e.shift)
				if code != nil {
					code.UnfoldAll()
				}
				u.input.record(id, snapshot, *value, sel, e, false)
				layout(*value)
			}
		case e.drag:
			line := min(len(lines)-1, int(max(0, e.y-b.Y+v.offset)/h))
			if code != nil && e.x < b.X {
				if e.press && numbers[line] > 0 {
					if e.mods.Shift() {
						code.ToggleBookmark(numbers[line])
					} else {
						code.ToggleBreakpoint(numbers[line])
					}
				}
				continue
			}
			pos := index(line, e.x-b.X-shift(line)+sel.offset, u.input.textHitFraction(id, e))
			if code != nil && e.press {
				if e.mods&ModShortcut != 0 {
					code.Extra = append(code.Extra, CodeRange{min(sel.anchor, sel.cursor), max(sel.anchor, sel.cursor)})
				} else {
					code.Extra = nil
				}
			}
			u.input.selectAt(id, &sel, *value, pos, e, false)
		case e.key == keyHome || e.key == keyEnd || e.key == keyUp || e.key == keyDown:
			if !v.textLayout.vertical && (e.key == keyUp || e.key == keyDown) {
				v.textLayout.preferredX = caretAt(l, sel.cursor)
				v.textLayout.vertical = true
			}
			switch e.key {
			case keyHome:
				sel.cursor = l.start
			case keyEnd:
				sel.cursor = index(j, b.W+h, .5)
				if o.NoWrap {
					sel.cursor = l.end
				}
			case keyUp:
				if j > 0 {
					sel.cursor = index(j-1, v.textLayout.preferredX, .5)
				}
			case keyDown:
				if j+1 < len(lines) {
					sel.cursor = index(j+1, v.textLayout.preferredX, .5)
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
			if code == nil || o.ReadOnly || !code.edit(value, &sel, e) {
				sel.fieldEdit(value, e, u.input.copyText, true, o.ReadOnly, o.MaxLength)
			}
			if old != *value {
				if code != nil {
					code.UnfoldAll()
				}
				u.input.record(id, snapshot, *value, sel, e, o.ReadOnly)
				layout(*value)
			}
		}
	}
	if o.Editor != nil {
		o.Editor.Select(sel.anchor, sel.cursor)
	}
	if node != nil {
		node.ReadOnly, node.Value = o.ReadOnly, *value
		node.Anchor, node.Cursor = sel.anchor, sel.cursor
	}
	v.measure(float32(len(lines)) * h)
	if o.Scroll != nil && o.Scroll.Reveal != nil {
		r := o.Scroll.Reveal
		v.reveal(r.Y, r.H)
		o.Scroll.Reveal = nil
	}
	focused := u.input.focus == id
	caret := lineAt(sel.cursor)
	if focused {
		if o.NoWrap {
			x := caretAt(lines[caret], sel.cursor)
			sel.offset = max(0, min(sel.offset, x, width(lines[caret].start, lines[caret].end)-b.W), x-b.W)
		}
		if moved || len(events) > 0 || u.input.editor != id || u.focusRequest == id {
			v.reveal(float32(caret)*h, h)
		}
		u.input.editor, u.input.selection = id, sel
	} else {
		sel.offset = 0
	}
	body := *u
	body.view = v
	if focused && u.input.wantHandles {
		if Backend == "goiios" && !o.ReadOnly && len(*value) <= 16<<10 {
			u.input.imePreview.Available = true
			u.input.imePreview.Text = *value
			u.input.imePreview.Anchor, u.input.imePreview.Cursor = sel.anchor, sel.cursor
		}
		body.setTextHandles(*value, sel, o.ReadOnly, false, func(pos int) Rect {
			j := lineAt(pos)
			x := shift(j) + caretAt(lines[j], pos) - sel.offset
			if x < 0 || x > b.W {
				return Rect{}
			}
			return Rect{X: b.X + x, Y: b.Y + float32(j)*h - v.offset, W: 1, H: h}
		})
	}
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
		if code != nil {
			if j == caret {
				body.fill(row, u.Theme.Hover)
			}
			num := numbers[j]
			if code.Breakpoints[num] {
				body.fill(Rect{X: content.X, Y: row.Y + h/2 - 4, W: 8, H: 8}, u.Theme.Danger)
			}
			if code.Bookmarks[num] {
				body.fill(Rect{X: content.X + 9, Y: row.Y + 3, W: 3, H: h - 6}, u.Theme.Accent)
			}
			if code.folds[num] > num {
				body.label(Rect{X: row.X + row.W - 26, Y: row.Y, W: 26, H: h}, "…", u.Theme.Accent, 0)
			}
		}
		if o.LineNumbers && numbers[j] > 0 {
			body.alignedLabel(Rect{X: content.X, Y: row.Y, W: b.X - content.X - u.Theme.Gap, H: h}, strconv.Itoa(numbers[j]), u.Theme.Muted, AlignRight)
		}
		paintRange := func(a, z int, y, height float32, color Color, extend bool) {
			paint := func(left, right float32) {
				left, right = max(0, left-sel.offset), min(row.W, right-sel.offset)
				if right > left {
					body.fill(Rect{X: row.X + left, Y: y, W: right - left, H: height}, color)
				}
			}
			if line := v.textLayout.shaped(l); line != nil {
				line.ranges(a-l.start, z-l.start, u.scale, paint)
				if extend {
					paint(line.width/u.scale, row.W+sel.offset)
				}
				return
			}
			right := width(l.start, min(z, l.end))
			if extend {
				right = row.W + sel.offset
			}
			paint(width(l.start, max(a, l.start)), right)
		}
		if focused && lo != hi && lo <= l.end && hi > l.start {
			paintRange(lo, hi, row.Y, h, s.Selection, hi > l.end)
		}
		if code != nil {
			for _, r := range code.Extra {
				if r.End < l.start || r.Start > l.end {
					continue
				}
				if r.Start == r.End {
					left := caretAt(l, max(l.start, min(l.end, r.Start))) - sel.offset
					if left >= 0 && left < row.W {
						body.fill(Rect{X: row.X + left, Y: row.Y + 2, W: 1, H: h - 4}, s.Caret)
					}
				} else {
					paintRange(r.Start, r.End, row.Y, h, s.Selection, false)
				}
			}
			for _, p := range code.match {
				if p >= l.start && p < l.end {
					paintRange(p, p+1, row.Y+h-3, 2, u.Theme.Accent, false)
				}
			}
			for _, d := range code.Diagnostics {
				if d.End <= l.start || d.Start >= l.end {
					continue
				}
				paintRange(d.Start, d.End, row.Y+h-2, 2, u.Theme.Danger, false)
				if contains(row, u.input.x, u.input.y) {
					at := index(j, u.input.x-row.X+sel.offset, 1)
					if at >= d.Start && at < d.End {
						code.Hover = d.Message
					}
				}
			}
			advance := face.width(" ", u.scale)
			if advance > 0 {
				leading := true
				for k := 0; k < l.end-l.start; k++ {
					if (*value)[l.start+k] != ' ' {
						leading = false
						if !code.Whitespace {
							break
						}
						continue
					}
					if !code.Whitespace && k%code.width() != 0 {
						continue
					}
					x := caretAt(l, l.start+k) - sel.offset
					if x > row.W {
						break
					}
					if x < 0 {
						continue
					}
					if leading && k%code.width() == 0 {
						body.fill(Rect{X: row.X + x, Y: row.Y, W: 1, H: h}, u.Theme.Divider)
					}
					if code.Whitespace {
						body.fill(Rect{X: row.X + x + advance/2, Y: row.Y + h/2, W: 2, H: 2}, u.Theme.Muted)
					}
				}
			}
		}
		start, offset := v.textLayout.visibleStart(l, sel.offset)
		if node != nil {
			readerLine(node, face, (*value)[l.start:l.end], l.start, v.textLayout.shaped(l), row, u.scale, sel.offset)
		}
		if *value == "" {
			body.alignedLabel(Rect{X: b.X, Y: row.Y, W: b.W, H: h}, placeholder, s.Placeholder, s.Align)
		} else if layout := v.textLayout.shaped(l); layout != nil || len(o.Spans) > 0 && before == *value {
			// Find the first span overlapping this visible line. The glyph
			// loop keeps kerning across adjacent color changes.
			spans := o.Spans
			if before != *value {
				spans = nil
			}
			at := sort.Search(len(spans), func(i int) bool { return spans[i].End > start })
			spans = spans[at:]
			end := sort.Search(len(spans), func(i int) bool { return spans[i].Start >= l.end })
			spans = spans[:end]
			for _, span := range spans {
				if span.Underline.A == 0 || span.End <= span.Start {
					continue
				}
				paintRange(span.Start, span.End, row.Y+h-3, 1, span.Underline, false)
			}
			line := (*value)[start:l.end]
			visible := body.visible(row)
			if visible.W > 0 && visible.H > 0 {
				draw := func() { u.check(face.drawLine(u.r, row, visible, line, s.Text, u.scale, offset, start, spans, layout)) }
				if u.pending != nil {
					spans = slices.Clone(spans)
					u.pending = append(u.pending, draw)
				} else {
					draw()
				}
			}
		} else {
			body.label(row, (*value)[start:l.end], s.Text, offset)
		}
		if focused && j == caret && !o.ReadOnly {
			x := row.X + min(row.W, caretAt(l, sel.cursor)-sel.offset)
			body.fill(Rect{X: x, Y: row.Y + 2, W: s.CaretWidth, H: h - 4}, s.Caret)
			body.drawPreedit(id, row, x, false)
		}
	}
	u.scrollbar(v)
	if o.Scroll != nil {
		o.Scroll.Offset.Y = v.offset
		o.Scroll.Visible = v.box
		o.Scroll.ContentHeight = float32(len(lines)) * h
	}
	return u.markChanged(id, before != *value)
}
