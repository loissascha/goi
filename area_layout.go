package goi

import (
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/math/fixed"
)

// Compare unchanged blocks with string equality. The byte boundaries may
// split UTF-8; only whole paragraphs or rune boundaries are reused below.
func sharedPrefix(a, b string) int {
	n := min(len(a), len(b))
	i := 0
	for i+1024 <= n && a[i:i+1024] == b[i:i+1024] {
		i += 1024
	}
	for i < n && a[i] == b[i] {
		i++
	}
	return i
}

func sharedSuffix(a, b string) int {
	i, j := len(a), len(b)
	for i >= 1024 && j >= 1024 && a[i-1024:i] == b[j-1024:j] {
		i -= 1024
		j -= 1024
	}
	for i > 0 && j > 0 && a[i-1] == b[j-1] {
		i--
		j--
	}
	return len(a) - i
}

// Each viewport owns its previous layout. Transfer the line storage to
// the new layout, replacing only paragraphs intersecting the change.
func (u *UI) reflow(old, next *areaLayout, width float32) []textLine {
	text := next.key.text
	if old == nil {
		return u.wrap(text, width)
	}
	prev := old.key.text
	key := old.key
	key.text = text
	if key != next.key || old.bodyWidth != next.bodyWidth || len(text) < len(prev)/4 {
		return u.wrap(text, width)
	}
	prefix := sharedPrefix(prev, text)
	if len(old.long) > 0 {
		next.long = old.long
		for start, marks := range next.long {
			// A mark stores the advance *before* its rune. Drop the
			// boundary mark too, in case the new rune starts differently.
			n := sort.Search(len(marks), func(i int) bool { return marks[i].at >= prefix })
			if n == 0 || n < cap(marks)/4 {
				delete(next.long, start)
			} else {
				next.long[start] = marks[:n]
			}
		}
	}
	start := strings.LastIndexByte(text[:prefix], '\n') + 1
	suffix := sharedSuffix(prev[prefix:], text[prefix:])
	end := len(text)
	if i := strings.IndexByte(text[len(text)-suffix:], '\n'); i >= 0 {
		end = len(text) - suffix + i
	}
	delta := len(text) - len(prev)
	lines := old.lines
	lo := sort.Search(len(lines), func(i int) bool { return lines[i].start >= start })
	hi := sort.Search(len(lines), func(i int) bool { return lines[i].start > end-delta })
	middle := u.wrap(text[start:end], width)
	for i := range middle {
		middle[i].start += start
		middle[i].end += start
	}
	lines = slices.Replace(lines, lo, hi, middle...)
	if delta != 0 {
		for i := lo + len(middle); i < len(lines); i++ {
			lines[i].start += delta
			lines[i].end += delta
		}
	}
	if len(lines) < cap(lines)/4 {
		lines = slices.Clone(lines)
	}
	return lines
}

func resizeNumbers(old *areaLayout, n int) []int {
	if old != nil && cap(old.numbers) >= n && cap(old.numbers)/4 <= n {
		out := old.numbers[:n]
		clear(out)
		return out
	}
	return make([]int, n)
}

// Keep sparse advance checkpoints only for long unwrapped lines that
// need measurement. Positions use font.MeasureString's fixed-point units.
type lineMark struct {
	at   int
	x    fixed.Int26_6
	prev rune
}

func (a *areaLayout) measure(start, end int) fixed.Int26_6 {
	if a.long == nil {
		a.long = make(map[int][]lineMark)
	}
	marks := a.long[start]
	n := sort.Search(len(marks), func(i int) bool { return marks[i].at > end })
	m := lineMark{at: start, prev: -1}
	if n > 0 {
		m = marks[n-1]
	}
	x, prev := m.x, m.prev
	last := m.at
	face := a.key.font.face
	for i, r := range a.key.text[m.at:end] {
		at := i + m.at
		if n == len(marks) && at-last >= 128 {
			marks = append(marks, lineMark{at, x, prev})
			last = at
			n++
		}
		if prev >= 0 {
			x += face.Kern(prev, r)
		}
		adv, _ := face.GlyphAdvance(r)
		x += adv
		prev = r
	}
	a.long[start] = marks
	return x
}

func (a *areaLayout) advance(start, end int) float32 {
	if !a.key.noWrap || end-start < 1024 {
		return a.key.font.width(a.key.text[start:end], a.key.scale)
	}
	return float32(a.measure(start, end)) / (64 * a.key.scale)
}

// Start one block early to include overhanging glyphs. Account for
// kerning across the cut before handing the suffix to draw or hit-test.
func (a *areaLayout) visibleStart(l textLine, x float32) (int, float32) {
	if !a.key.noWrap || x <= 0 || l.end-l.start < 1024 {
		return l.start, x
	}
	a.measure(l.start, l.end)
	marks := a.long[l.start]
	scale := 64 * a.key.scale
	i := sort.Search(len(marks), func(i int) bool { return float32(marks[i].x)/scale >= x })
	if i < 2 {
		return l.start, x
	}
	m := marks[i-2]
	r, _ := utf8.DecodeRuneInString(a.key.text[m.at:l.end])
	return m.at, x - float32(m.x+a.key.font.face.Kern(m.prev, r))/scale
}
