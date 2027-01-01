package goi

import "unicode/utf8"

func utf16ByteOffset(text string, units int) int {
	for i, r := range text {
		if units <= 0 {
			return i
		}
		units--
		if r > 0xffff {
			units--
		}
	}
	return len(text)
}

// Composition is provisional IME text. Start and End delimit the selected
// segment within Text in UTF-8 bytes. Committed input arrives via EditText.
type Composition struct {
	Text       string
	Start, End int
}

func (i *input) composing() bool   { return i.preeditID == i.focus && i.preedit.Text != "" }
func (i *input) clearComposition() { i.preeditID = ""; i.preedit = Composition{} }
func (s *windowState) setPreedit(text string, start, length int) {
	s.clearComposition()
	if text == "" || !s.editing() {
		return
	}
	offset := func(n int) int {
		for at := range text {
			if n <= 0 {
				return at
			}
			n--
		}
		return len(text)
	}
	if start < 0 {
		start = utf8.RuneCountInString(text)
	}
	start = min(start, len(text))
	s.preeditID = s.focus
	s.preedit = Composition{text, offset(start), offset(start + min(len(text), max(0, length)))}
}

// TextComposition supplies a window-coordinate caret and returns preedit
// text for a focused custom editor. Call after EditText. Draw it separately.
func (u *UI) TextComposition(id string, caret Rect) Composition {
	if !u.canDraw() || !u.canFocus() {
		return Composition{}
	}
	return u.composition(u.widgetID(id), caret)
}

func (u *UI) composition(id string, caret Rect) Composition {
	if id == "" || u.input.focus != id {
		return Composition{}
	}
	u.input.textCaret = u.visible(caret)
	if u.input.composing() {
		return u.input.preedit
	}
	return Composition{}
}

func (u *UI) drawPreedit(id string, b Rect, x float32, password bool) {
	c := u.composition(id, Rect{X: x, Y: b.Y, W: 1, H: b.H})
	if c.Text == "" || b.W <= 0 {
		return
	}
	f := u.typeface()
	text := fieldText(c.Text, password)
	width := func(n int) float32 {
		if password {
			return f.width(fieldText(c.Text[:n], true), u.scale)
		}
		return f.caretAt(text, n, u.scale)
	}
	left, right := width(c.Start), width(c.End)
	w := min(b.W, f.width(text, u.scale)+2)
	b.X = min(max(b.X, x), b.X+b.W-w)
	b.W = w
	offset := max(0, right-w+2)
	u.fill(b, u.Theme.Hover)
	paint := func(a, z float32) {
		a, z = max(0, a-offset), min(w, z-offset)
		if z > a {
			u.fill(Rect{X: b.X + a, Y: b.Y, W: z - a, H: b.H}, u.Theme.Accent)
		}
	}
	if l := f.shaped(text); l != nil && c.Start != c.End {
		l.ranges(c.Start, c.End, u.scale, paint)
	} else {
		paint(left, right)
	}
	u.label(b, text, u.Theme.Text, offset)
	u.fill(Rect{X: b.X, Y: b.Y + b.H - 2, W: w, H: 2}, u.Theme.Accent)
	x = b.X + min(w-1, right-offset)
	u.fill(Rect{X: x, Y: b.Y, W: 1, H: b.H}, u.Theme.Text)
	u.composition(id, Rect{X: x, Y: b.Y, W: 1, H: b.H})
}
