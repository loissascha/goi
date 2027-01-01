package goi

import (
	"slices"
	"sort"
	"strings"
	"sync"

	"golang.org/x/image/font/gofont/gomono"
)

// CodeRange is a half-open range of UTF-8 bytes.
type CodeRange struct{ Start, End int }
type Diagnostic struct {
	CodeRange
	Message string
}
type Completion struct {
	Label, Insert string
	Replace       *CodeRange // nil replaces the current selection
}

// AcceptCompletion applies a suggestion for the current text as one edit.
func (c *CodeEditor) AcceptCompletion(index int) bool {
	if c.ReadOnly || index < 0 || index >= len(c.Completions) {
		return false
	}
	item := c.Completions[index]
	if r := item.Replace; r != nil {
		if r.Start < 0 || r.End < r.Start || r.End > len(c.Text) {
			return false
		}
		c.Editor.Select(r.Start, r.End)
	}
	c.Extra = nil
	c.Insert(item.Insert)
	c.Completions = nil
	return true
}

// CodeEditor owns one document. Keep it across frames. Lines are one-based;
// offsets and selections are UTF-8 bytes. TabWidth defaults to four spaces.
type CodeEditor struct {
	Text                                string
	Editor                              TextEditor
	Scroll                              ScrollState
	TabWidth                            int
	Wrap, Whitespace, Minimap, ReadOnly bool
	DisablePairs, DisableIndent         bool
	Font                                *Typeface
	Bookmarks, Breakpoints              map[int]bool
	Diagnostics                         []Diagnostic
	Completions                         []Completion
	Hover                               string
	Extra                               []CodeRange
	Syntax                              Highlighter
	folds                               map[int]int
	revision                            uint64
	match                               [2]int
	lastText                            string
	lastCursor                          int
	pending                             *editSnapshot
	reveal                              bool
}

var monoFont = sync.OnceValue(func() *Typeface { f, _ := NewTypeface("Go Mono", gomono.TTF); return f })

func (c *CodeEditor) line(n int) (int, int) {
	at := 0
	for i := 1; i < n; i++ {
		j := strings.IndexByte(c.Text[at:], '\n')
		if j < 0 {
			return len(c.Text), len(c.Text)
		}
		at += j + 1
	}
	s, _, _ := strings.Cut(c.Text[at:], "\n")
	return at, at + len(s)
}
func (c *CodeEditor) GoTo(line int) {
	c.Extra = nil
	a, _ := c.line(line)
	c.Editor.Select(a, a)
	c.UnfoldAll()
	c.reveal = true
}
func (c *CodeEditor) Find(query string, back bool) bool {
	if !c.Editor.Find(c.Text, query, back) {
		return false
	}
	c.Extra = nil
	c.UnfoldAll()
	c.reveal = true
	return true
}
func (c *CodeEditor) ToggleBookmark(line int)   { toggleMark(&c.Bookmarks, line) }
func (c *CodeEditor) ToggleBreakpoint(line int) { toggleMark(&c.Breakpoints, line) }
func toggleMark(m *map[int]bool, n int) {
	if *m == nil {
		*m = map[int]bool{}
	}
	if (*m)[n] {
		delete(*m, n)
	} else if n > 0 {
		(*m)[n] = true
	}
}
func (c *CodeEditor) UnfoldAll() {
	if len(c.folds) > 0 {
		c.folds = nil
		c.revision++
	}
}
func (c *CodeEditor) ToggleFold(first, last int) {
	if first < 1 || last <= first {
		return
	}
	if c.folds == nil {
		c.folds = make(map[int]int)
	}
	if _, ok := c.folds[first]; ok {
		delete(c.folds, first)
	} else {
		c.folds[first] = last
		c.Editor.Select(c.lineEnd(first), c.lineEnd(first))
	}
	c.revision++
}
func (c *CodeEditor) lineEnd(n int) int { _, z := c.line(n); return z }
func (c *CodeEditor) width() int {
	if c.TabWidth <= 0 {
		return 4
	}
	return min(32, c.TabWidth)
}
func (c *CodeEditor) before() {
	if c.pending == nil {
		c.pending = &editSnapshot{c.Text, selection{anchor: c.Editor.Anchor, cursor: c.Editor.Cursor}}
	}
	c.UnfoldAll()
}
func (c *CodeEditor) ReplaceAll(query, replacement string) int {
	if query == "" || c.ReadOnly {
		return 0
	}
	n := strings.Count(c.Text, query)
	if n > 0 {
		c.before()
		c.Text = strings.ReplaceAll(c.Text, query, replacement)
		c.Editor.Select(0, 0)
		c.Extra = nil
	}
	return n
}
func (c *CodeEditor) Insert(text string) {
	if c.ReadOnly {
		return
	}
	c.before()
	s := selection{anchor: c.Editor.Anchor, cursor: c.Editor.Cursor}
	s.clamp(c.Text)
	if !c.multi(&c.Text, &s, action{text: text}) {
		a, z := min(s.anchor, s.cursor), max(s.anchor, s.cursor)
		c.Text = c.Text[:a] + text + c.Text[z:]
		s.cursor = clusterCeil(c.Text, a+len(text))
		s.anchor = s.cursor
	}
	c.Editor.Select(s.anchor, s.cursor)
}

// InsertSnippet selects the first ${1:placeholder} or positions the caret at $0.
func (c *CodeEditor) InsertSnippet(snippet string) {
	if c.ReadOnly {
		return
	}
	c.Extra = nil
	start, end := -1, -1
	var b strings.Builder
	for len(snippet) > 0 {
		if strings.HasPrefix(snippet, "$0") {
			if start < 0 {
				start = b.Len()
				end = start
			}
			snippet = snippet[2:]
			continue
		}
		if strings.HasPrefix(snippet, "${") {
			if token, rest, ok := strings.Cut(snippet[2:], "}"); ok {
				idx, s, _ := strings.Cut(token, ":")
				if idx == "1" {
					start = b.Len()
					end = start + len(s)
				}
				b.WriteString(s)
				snippet = rest
				continue
			}
		}
		b.WriteByte(snippet[0])
		snippet = snippet[1:]
	}
	c.Insert(b.String())
	if start >= 0 {
		base := c.Editor.Cursor - b.Len()
		c.Editor.Select(base+start, base+end)
	}
}
func (c *CodeEditor) ToggleComment() {
	if c.ReadOnly {
		return
	}
	a, z := c.Editor.Selection()
	a = max(0, min(a, len(c.Text)))
	z = max(a, min(z, len(c.Text)))
	a = strings.LastIndexByte(c.Text[:a], '\n') + 1
	if z > a && c.Text[z-1] == '\n' {
		z--
	} else if i := strings.IndexByte(c.Text[z:], '\n'); i >= 0 {
		z += i
	} else {
		z = len(c.Text)
	}
	lines := strings.Split(c.Text[a:z], "\n")
	remove := true
	for _, s := range lines {
		if !strings.HasPrefix(s, "//") {
			remove = false
			break
		}
	}
	for j, s := range lines {
		if remove {
			lines[j] = strings.TrimPrefix(s[2:], " ")
		} else {
			lines[j] = "// " + s
		}
	}
	c.before()
	c.Extra = nil
	body := strings.Join(lines, "\n")
	c.Text = c.Text[:a] + body + c.Text[z:]
	c.Editor.Select(a, a+len(body))
}

// Rectangle selects grapheme columns [left,right) on an inclusive line range.
func (c *CodeEditor) Rectangle(first, last, left, right int) {
	c.Extra = nil
	c.UnfoldAll()
	c.reveal = true
	if first < 1 || last < first {
		return
	}
	at, _ := c.line(first)
	for line := first; line <= last; line++ {
		s, _, more := strings.Cut(c.Text[at:], "\n")
		a, _ := clusterColumn(s, max(0, min(left, right)))
		z, _ := clusterColumn(s, max(0, max(left, right)))
		if line == first {
			c.Editor.Select(at+a, at+z)
		} else {
			c.Extra = append(c.Extra, CodeRange{at + a, at + z})
		}
		if !more {
			break
		}
		at += len(s) + 1
	}
}

func (c *CodeEditor) multi(text *string, s *selection, e action) bool {
	if len(c.Extra) == 0 || e.text == "" && e.key != keyDelete && e.key != keyBackspace {
		return false
	}
	ranges := append([]CodeRange{{min(s.anchor, s.cursor), max(s.anchor, s.cursor)}}, c.Extra...)
	for i, r := range ranges {
		r.Start, r.End = clusterFloor(*text, min(r.Start, r.End)), clusterFloor(*text, max(r.Start, r.End))
		if r.Start == r.End {
			if e.key == keyDelete {
				r.End = nextCluster(*text, r.End)
			} else if e.key == keyBackspace {
				r.Start = previousCluster(*text, r.Start)
			}
		}
		ranges[i] = r
	}
	sort.Slice(ranges, func(i, j int) bool { return ranges[i].Start < ranges[j].Start })
	var b strings.Builder
	at := 0
	c.Extra = nil
	for j, r := range ranges {
		if r.Start < at || j > 0 && ranges[j-1].Start == r.Start {
			continue
		}
		b.WriteString((*text)[at:r.Start])
		b.WriteString(e.text)
		at = r.End
		if j == 0 {
			s.anchor = b.Len()
			s.cursor = b.Len()
		} else {
			c.Extra = append(c.Extra, CodeRange{b.Len(), b.Len()})
		}
	}
	b.WriteString((*text)[at:])
	*text = b.String()
	return true
}

func (c *CodeEditor) edit(text *string, s *selection, e action) bool {
	if e.deletion != nil || e.imeRange != nil {
		c.Extra = nil
		return false
	}
	if e.key == keyEnter {
		e.text = "\n"
		if !c.DisableIndent {
			line := (*text)[strings.LastIndexByte((*text)[:s.cursor], '\n')+1 : s.cursor]
			e.text += line[:len(line)-len(strings.TrimLeft(line, " \t"))]
			if strings.HasSuffix(strings.TrimSpace(line), "{") {
				e.text += strings.Repeat(" ", c.width())
			}
		}
	}
	e.text = cleanText(strings.ReplaceAll(e.text, "\t", strings.Repeat(" ", c.width())), true)
	if c.multi(text, s, e) {
		return true
	}
	if e.text == "" {
		if e.key != keyCopy {
			c.Extra = nil
		}
		return false
	}
	if !c.DisablePairs && !e.paste && len(e.text) == 1 {
		const open = "([{\"'`"
		const close = ")]}\"'`"
		if s.cursor == s.anchor && s.cursor < len(*text) && (*text)[s.cursor] == e.text[0] && strings.Contains(close, e.text) {
			s.cursor++
			s.anchor = s.cursor
			return true
		}
		if j := strings.Index(open, e.text); j >= 0 {
			a, z := min(s.anchor, s.cursor), max(s.anchor, s.cursor)
			*text = (*text)[:a] + e.text + (*text)[a:z] + close[j:j+1] + (*text)[z:]
			s.anchor++
			s.cursor++
			return true
		}
	}
	s.edit(text, e, nil, true)
	return true
}

func (c *CodeEditor) brackets() {
	if c.Text == c.lastText && c.lastCursor == c.Editor.Cursor {
		return
	}
	c.lastText, c.lastCursor = c.Text, c.Editor.Cursor
	c.match = [2]int{-1, -1}
	for _, i := range []int{c.Editor.Cursor, c.Editor.Cursor - 1} {
		if i < 0 || i >= len(c.Text) {
			continue
		}
		const pairs = "()[]{}"
		k := strings.IndexByte(pairs, c.Text[i])
		if k < 0 {
			continue
		}
		step := 1
		if k%2 != 0 {
			step = -1
		}
		level := 1
		for j := i + step; j >= 0 && j < len(c.Text); j += step {
			if c.Text[j] == pairs[k] {
				level++
			} else if c.Text[j] == pairs[k^1] {
				level--
			}
			if level == 0 {
				c.match = [2]int{i, j}
				return
			}
		}
		return
	}
}

// CodeEditor uses the ordinary text area for input, history, shaping and IME.
func (u *UI) CodeEditor(id string, c *CodeEditor, height float32) bool {
	body := u
	if u.LocalShortcut(id, ModShortcut, '/') && !u.disabled {
		c.ToggleComment()
	}
	changed := false
	if c.pending != nil {
		c.reveal = true
		key := u.widgetID(id)
		u.input.history(key, c.pending.text, false)
		u.input.record(key, *c.pending, c.Text, selection{anchor: c.Editor.Anchor, cursor: c.Editor.Cursor}, action{}, false)
		changed = c.pending.text != c.Text
		c.pending = nil
	}
	if c.reveal && !u.disabled {
		u.Focus(id)
		c.reveal = false
	}
	if c.Minimap {
		split := u.Split(Flex(1), Fixed(50))
		body = split[0]
		c.mapView(split[1], id+"/map", height)
	}
	c.Hover = ""
	c.brackets()
	spans := c.Syntax.Update(c.Text, u.Theme)
	o := TextAreaOptions{Scroll: &c.Scroll, Editor: &c.Editor, NoWrap: !c.Wrap, LineNumbers: true, Indent: c.width(), Spans: spans, ReadOnly: c.ReadOnly}
	old := body.Theme.Typeface
	body.Theme.Typeface = c.Font
	if c.Font == nil {
		body.Theme.Typeface = monoFont()
	}
	edited := body.textArea(id, "Source", &c.Text, height, o, c)
	body.Theme.Typeface = old
	if edited {
		c.UnfoldAll()
		u.RequestRedraw()
	}
	if c.Hover != "" {
		u.Tooltip(id, c.Hover)
	}
	return edited || changed
}

func (c *CodeEditor) mapView(u *UI, id string, height float32) {
	s := u.Widget(id, height, func(w WidgetContext) error {
		b := w.Bounds
		lines := c.Syntax.lines
		rows := min(len(lines), int(b.H)/2)
		for j := 0; j < rows; j++ {
			y := j * 2
			i := j * len(lines) / rows
			w.UI.fill(Rect{X: b.X, Y: b.Y + float32(y), W: min(b.W, float32(len(lines[i].text))*.55), H: 1}, w.Theme.Muted)
		}
		scale := b.H / max(1, c.Scroll.ContentHeight)
		w.UI.border(Rect{X: b.X, Y: b.Y + c.Scroll.Offset.Y*scale, W: b.W, H: min(b.H, max(3, c.Scroll.Visible.H*scale))}, 0, 1, w.Theme.Accent)
		return nil
	})
	u.Describe(id, Accessible{Name: "Source overview", Role: RoleButton})
	if s.Pointer.Held || s.Clicked {
		c.Scroll.Offset.Y = max(0, s.Pointer.Y/max(1, height)*c.Scroll.ContentHeight-height/2)
		u.RequestRedraw()
	}
}

// DiffLines returns a compact line diff. Each replacement is a deletion and
// insertion. A bounded lookahead avoids a quadratic comparison on large files.
func DiffLines(before, after string) []string {
	a, b := strings.Split(before, "\n"), strings.Split(after, "\n")
	var out []string
	for len(a) > 0 && len(b) > 0 {
		if a[0] == b[0] {
			out = append(out, "  "+a[0])
			a, b = a[1:], b[1:]
			continue
		}
		i, j := slices.Index(a[:min(64, len(a))], b[0]), slices.Index(b[:min(64, len(b))], a[0])
		if i < 0 && j < 0 {
			out = append(out, "- "+a[0], "+ "+b[0])
			a, b = a[1:], b[1:]
		} else if j < 0 || i >= 0 && i <= j {
			out = append(out, "- "+a[0])
			a = a[1:]
		} else {
			out = append(out, "+ "+b[0])
			b = b[1:]
		}
	}
	for _, s := range a {
		out = append(out, "- "+s)
	}
	for _, s := range b {
		out = append(out, "+ "+s)
	}
	return out
}
