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
	s.anchor, s.cursor = clusterFloor(text, s.anchor), clusterFloor(text, s.cursor)
}

// Skip separators, then traverse one word in the requested direction.
// Keep combining marks with their base letters and return a UTF-8 byte index.
func wordBoundary(text string, pos int, forward bool) int {
	if lo, hi, ok := unicodeWord(text, pos, forward); ok {
		if forward {
			return hi
		}
		return lo
	}
	inWord := false
	for {
		var r rune
		var n int
		if forward {
			r, n = utf8.DecodeRuneInString(text[pos:])
		} else {
			r, n = utf8.DecodeLastRuneInString(text[:pos])
			n = -n
		}
		word := textClass(r) == wordRune
		if n == 0 || inWord && !word {
			return pos
		}
		inWord = word
		pos += n
	}
}

func (s *selection) apply(value *string, e action, copyText func(string) bool) {
	s.edit(value, e, copyText, false)
}

// Android IMEs count UTF-16 units or code points, excluding the selection.
// Bound the work by the actual string, even for an oversized clear request.
type surroundingDelete struct {
	before, after int
	codePoints    bool
}

func (d surroundingDelete) apply(value *string, s *selection) {
	text := *value
	lo, hi := min(s.anchor, s.cursor), max(s.anchor, s.cursor)
	left, right := lo, hi
	for left > 0 && d.before > 0 {
		r, n := utf8.DecodeLastRuneInString(text[:left])
		left -= n
		d.before--
		if !d.codePoints && r > 0xffff {
			d.before--
		}
	}
	for right < len(text) && d.after > 0 {
		r, n := utf8.DecodeRuneInString(text[right:])
		right += n
		d.after--
		if !d.codePoints && r > 0xffff {
			d.after--
		}
	}
	left, right = clusterFloor(text, left), clusterCeil(text, right)
	*value = text[:left] + text[lo:hi] + text[right:]
	s.anchor -= lo - left
	s.cursor -= lo - left
	s.clamp(*value)
}

func (s *selection) edit(value *string, e action, copyText func(string) bool, multiline bool) {
	if e.deletion != nil {
		e.deletion.apply(value, s)
		return
	}
	text := *value
	lo, hi := min(s.anchor, s.cursor), max(s.anchor, s.cursor)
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
			move(previousCluster(text, s.cursor))
		}
		return
	case keyRight:
		if !e.shift && lo != hi {
			move(hi)
		} else {
			move(nextCluster(text, s.cursor))
		}
		return
	case keyHome:
		move(0)
		return
	case keyEnd:
		move(len(text))
		return
	case keyWordLeft, keyWordRight:
		if e.key == keyWordRight {
			move(clusterCeil(text, wordBoundary(text, s.cursor, true)))
		} else {
			move(clusterFloor(text, wordBoundary(text, s.cursor, false)))
		}
		return
	case keyDeleteWordLeft, keyDeleteWordRight, keyDeleteToStart, keyDeleteToEnd:
		if lo == hi {
			switch e.key {
			case keyDeleteWordLeft:
				lo = wordBoundary(text, lo, false)
			case keyDeleteWordRight:
				hi = wordBoundary(text, hi, true)
			case keyDeleteToStart:
				lo = 0
				if multiline {
					lo = strings.LastIndexByte(text[:s.cursor], '\n') + 1
				}
			case keyDeleteToEnd:
				hi = len(text)
				if multiline {
					if n := strings.IndexByte(text[s.cursor:], '\n'); n >= 0 {
						hi = s.cursor + n
					}
				}
			}
		}
	case keyBackspace:
		if lo == hi {
			lo = previousCluster(text, lo)
		}
	case keyDelete:
		if lo == hi {
			hi = nextCluster(text, hi)
		}
	default:
		insert = cleanText(e.text, multiline)
		if insert == "" {
			return
		}
	}
	lo, hi = clusterFloor(text, lo), clusterCeil(text, hi)
	*value = text[:lo] + insert + text[hi:]
	s.cursor = clusterCeil(*value, lo+len(insert))
	s.anchor = s.cursor
}

func cleanText(text string, multiline bool) string {
	if multiline {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	}
	return strings.Map(func(r rune) rune {
		if multiline && (r == '\n' || r == '\u2028' || r == '\u2029') {
			return '\n'
		}
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return -1
		}
		return r
	}, text)
}

// Match the glyph advances and kerning used in textCache.draw.
func (c *textCache) indexAt(text string, x, scale float32) int {
	return c.advanceTo(text, x, scale, 0.5)
}

// Hit testing uses the glyph midpoint; wrapping requires the whole advance.
func (c *textCache) advanceTo(text string, x, scale, fraction float32) int {
	if l := c.shaped(text); l != nil {
		return l.hit(x*scale, fraction)
	}
	return c.simpleAdvance(text, x, scale, fraction)
}

func (c *textCache) simpleAdvance(text string, x, scale, fraction float32) int {
	var prev rune
	var pos float32
	for i, r := range text {
		if prev != 0 {
			pos += float32(c.face.Kern(prev, r)) / (64 * scale)
		}
		advance, _ := c.face.GlyphAdvance(r)
		width := float32(advance) / (64 * scale)
		if x < pos+width*fraction {
			return i
		}
		pos += width
		prev = r
	}
	return len(text)
}
