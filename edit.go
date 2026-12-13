package goi

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Positions are UTF-8 byte offsets. The application owns the string and can
// replace it between frames, including with a shorter multi-byte value.
type selection struct {
	anchor, cursor int
	offset         float32
}

func (s *selection) clamp(text string) {
	boundary := func(p int) int {
		p = min(p, len(text))
		for p > 0 && p < len(text) && !utf8.RuneStart(text[p]) {
			p--
		}
		return p
	}
	s.anchor, s.cursor = boundary(s.anchor), boundary(s.cursor)
}

func (s *selection) apply(value *string, e action, copyText func(string) bool) {
	text := *value
	lo, hi := min(s.anchor, s.cursor), max(s.anchor, s.cursor)
	_, prev := utf8.DecodeLastRuneInString(text[:s.cursor])
	_, next := utf8.DecodeRuneInString(text[s.cursor:])
	move := func(p int) {
		s.cursor = p
		if !e.shift {
			s.anchor = p
		}
	}
	insert := ""
	switch e.key {
	case keySelectAll:
		s.anchor, s.cursor = 0, len(text)
		return
	case keyCopy, keyCut:
		if lo == hi || copyText == nil || !copyText(text[lo:hi]) || e.key == keyCopy {
			return
		}
	case keyLeft:
		if !e.shift && lo != hi {
			move(lo)
		} else {
			move(s.cursor - prev)
		}
		return
	case keyRight:
		if !e.shift && lo != hi {
			move(hi)
		} else {
			move(s.cursor + next)
		}
		return
	case keyHome:
		move(0)
		return
	case keyEnd:
		move(len(text))
		return
	case keyBackspace:
		if lo == hi {
			lo -= prev
		}
	case keyDelete:
		if lo == hi {
			hi += next
		}
	default:
		insert = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
				return -1
			}
			return r
		}, e.text)
		if insert == "" {
			return
		}
	}
	*value = text[:lo] + insert + text[hi:]
	s.cursor = lo + len(insert)
	s.anchor = s.cursor
}

// Match the glyph advances and kerning used in textCache.draw.
func (c *textCache) indexAt(text string, x, scale float32) int {
	var prev rune
	var pos float32
	for i, r := range text {
		if prev != 0 {
			pos += float32(c.face.Kern(prev, r)) / (64 * scale)
		}
		advance, _ := c.face.GlyphAdvance(r)
		width := float32(advance) / (64 * scale)
		if x < pos+width/2 {
			return i
		}
		pos += width
		prev = r
	}
	return len(text)
}
