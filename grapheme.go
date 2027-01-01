package goi

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/segmenter"
)

// Keep the existing identifier and contiguous Han selection conventions,
// while using UAX #29 for apostrophes, decimals and script boundaries.
func unicodeWord(text string, pos int, forward bool) (int, int, bool) {
	start := strings.LastIndexByte(text[:pos], '\n') + 1
	line, _, _ := strings.Cut(text[start:], "\n")
	var seg segmenter.Segmenter
	if seg.InitWithString(line) != nil {
		return 0, 0, false
	}
	it := seg.WordIterator()
	var lo, hi int
	for it.Next() {
		w := it.Word()
		a := start + w.OffsetInBytes
		z := a + w.LengthInBytes
		if forward && z <= pos {
			continue
		}
		if !forward && a >= pos {
			break
		}
		lo, hi = a, z
		if forward {
			break
		}
	}
	if lo == hi {
		return 0, 0, false
	}
	r, _ := utf8.DecodeRuneInString(text[lo:hi])
	if unicode.Is(unicode.Han, r) {
		for lo > start {
			r, n := utf8.DecodeLastRuneInString(text[:lo])
			if !unicode.Is(unicode.Han, r) {
				break
			}
			lo -= n
		}
		for hi < len(text) {
			r, n := utf8.DecodeRuneInString(text[hi:])
			if !unicode.Is(unicode.Han, r) {
				break
			}
			hi += n
		}
	}
	return lo, hi, true
}

// graphemeAt returns the byte range containing p. A grapheme can have
// arbitrarily many marks, or depend on the parity of preceding flags.
// Only skip segmentation when both adjacent boundaries are unambiguous.
func graphemeAt(text string, p int) (int, int) {
	if p >= len(text) {
		return len(text), len(text)
	}
	for p > 0 && !utf8.RuneStart(text[p]) {
		p--
	}
	r, n := utf8.DecodeRuneInString(text[p:])
	end := p + n
	if r < 0x300 && r != '\r' && r != '\n' &&
		(p == 0 || text[p-1] < utf8.RuneSelf) && (end == len(text) || text[end] < utf8.RuneSelf) {
		return p, end
	}
	if r == '\n' {
		if p > 0 && text[p-1] == '\r' {
			return p - 1, end
		}
		return p, end
	}
	start := strings.LastIndexByte(text[:p], '\n') + 1
	line, _, more := strings.Cut(text[start:], "\n")
	if more {
		line = text[start : start+len(line)+1]
	}
	var seg segmenter.Segmenter
	if seg.InitWithString(line) == nil {
		it := seg.GraphemeIterator()
		for it.Next() {
			g := it.Grapheme()
			lo := start + g.OffsetInBytes
			if hi := lo + g.LengthInBytes; hi > p {
				return lo, hi
			}
		}
	}
	return p, end
}

func previousCluster(text string, p int) int {
	if p <= 0 {
		return 0
	}
	lo, _ := graphemeAt(text, p-1)
	return lo
}

func nextCluster(text string, p int) int {
	_, hi := graphemeAt(text, p)
	return hi
}

func clusterFloor(text string, p int) int {
	if p <= 0 || p >= len(text) {
		return max(0, min(p, len(text)))
	}
	if text[p] < utf8.RuneSelf && text[p-1] < utf8.RuneSelf && text[p] != '\n' {
		return p
	}
	lo, _ := graphemeAt(text, p)
	return lo
}

func clusterCeil(text string, p int) int {
	if lo := clusterFloor(text, p); lo < p {
		return nextCluster(text, lo)
	}
	return p
}

// Return the byte index at column limit, or the number of columns reached.
func clusterColumn(text string, limit int) (int, int) {
	var seg segmenter.Segmenter
	if seg.InitWithString(text) != nil {
		return len(text), utf8.RuneCountInString(text)
	}
	it := seg.GraphemeIterator()
	n := 0
	for it.Next() {
		if n == limit {
			return it.Grapheme().OffsetInBytes, n
		}
		n++
	}
	return len(text), n
}
