package goi

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/loissascha/goi/internal/backend"
)

func (u *UI) setTextHandles(text string, s selection, readOnly, password bool, caret func(int) Rect) {
	point := func(pos int) [3]float32 {
		b := u.visible(caret(pos))
		if b.W <= 0 || b.H <= 0 {
			return [3]float32{}
		}
		return [3]float32{b.X, b.Y, b.H}
	}
	h := backend.TextHandles{ReadOnly: readOnly, Password: password, HasText: text != "", Selected: s.anchor != s.cursor}
	h.Start = point(min(s.anchor, s.cursor))
	if h.Selected {
		h.End = point(max(s.anchor, s.cursor))
	}
	u.input.handles = h
}

// Text selects on press so a held second or third click can extend the
// selection. Other controls keep their existing release-based double click.
type clickSequence struct {
	id    string
	at    time.Time
	x, y  float32
	count uint8
}

func (c clickSequence) near(x, y float32) bool {
	dx, dy := x-c.x, y-c.y
	return dx*dx+dy*dy <= 16
}

func (c *clickSequence) press(id string, x, y float32, now time.Time, shift bool) uint8 {
	if shift || id == "" {
		*c = clickSequence{}
		return 1
	}
	count := uint8(1)
	if id == c.id && c.count < 3 && now.Sub(c.at) <= 500*time.Millisecond && c.near(x, y) {
		count = c.count + 1
	}
	*c = clickSequence{id, now, x, y, count}
	return count
}

type textDrag struct {
	id     string
	count  uint8
	lo, hi int
	x, y   float32
}

// Use the glyph under the pointer for whole words, and the nearest
// insertion point for character selection.
func (i *input) textHitFraction(id string, e action) float32 {
	if e.clicks >= 2 || !e.press && i.textDrag.id == id {
		return 1
	}
	return .5
}

func (i *input) selectAt(id string, s *selection, text string, pos int, e action, whole bool) {
	// Keep the other endpoint fixed even for a backwards selection. Do not
	// collapse the range when a finger passes over the opposite handle.
	if e.handle != 0 {
		lo, hi := min(s.cursor, s.anchor), max(s.cursor, s.anchor)
		switch e.handle {
		case -1:
			if pos < hi {
				s.anchor, s.cursor = hi, pos
			}
		case 1:
			if pos > lo {
				s.anchor, s.cursor = lo, pos
			}
		case 2:
			s.anchor, s.cursor = pos, pos
		}
		return
	}
	d := &i.textDrag
	if e.press {
		*d = textDrag{}
		if e.clicks >= 2 && !e.mods.Shift() {
			lo, hi := selectionUnit(text, pos, e.clicks, whole)
			*d = textDrag{id, e.clicks, lo, hi, e.x, e.y}
			s.anchor, s.cursor = lo, hi
			return
		}
		if !e.mods.Shift() {
			s.anchor = pos
		}
	}
	if d.id != id || d.count == 0 {
		s.cursor = pos
		return
	}
	// Revealing the selection may scroll the view between press and release.
	if e.x != d.x || e.y != d.y {
		lo, hi := selectionUnit(text, pos, d.count, whole)
		if lo < d.lo {
			s.anchor, s.cursor = d.hi, lo
		} else {
			s.anchor, s.cursor = d.lo, hi
		}
		s.clamp(text)
		d.x, d.y = e.x, e.y
	}
	if e.release {
		*d = textDrag{}
	}
}

func selectionUnit(text string, pos int, count uint8, whole bool) (int, int) {
	if whole {
		return 0, len(text)
	}
	if count == 3 {
		start := strings.LastIndexByte(text[:pos], '\n') + 1
		line, _, _ := strings.Cut(text[pos:], "\n")
		return start, pos + len(line)
	}
	if pos == len(text) || text[pos] == '\n' {
		if pos == 0 || text[pos-1] == '\n' {
			return pos, pos
		}
		_, n := utf8.DecodeLastRuneInString(text[:pos])
		pos -= n
	}
	r, n := utf8.DecodeRuneInString(text[pos:])
	if lo, hi, ok := unicodeWord(text, pos, true); ok && lo <= pos {
		return clusterFloor(text, lo), clusterCeil(text, hi)
	}
	kind := textClass(r)
	lo, hi := pos, pos+n
	for lo > 0 && text[lo-1] != '\n' {
		r, n := utf8.DecodeLastRuneInString(text[:lo])
		if textClass(r) != kind {
			break
		}
		lo -= n
	}
	for hi < len(text) && text[hi] != '\n' {
		r, n := utf8.DecodeRuneInString(text[hi:])
		if textClass(r) != kind {
			break
		}
		hi += n
	}
	return clusterFloor(text, lo), clusterCeil(text, hi)
}

type runeClass uint8

const (
	wordRune runeClass = iota
	spaceRune
	symbolRune
)

func textClass(r rune) runeClass {
	switch {
	case unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '_':
		return wordRune
	case unicode.IsSpace(r):
		return spaceRune
	default:
		return symbolRune
	}
}
