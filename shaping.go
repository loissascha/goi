package goi

import (
	"bytes"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	ubidi "github.com/go-text/typesetting/bidi"
	"github.com/go-text/typesetting/di"
	gt "github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/segmenter"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/unicode/bidi"
)

// Only immutable parsed data is shared between windows. Face and Harfbuzz
// caches are mutable and belong to one renderer at one pixel size.
type fontSource struct {
	data      []byte
	index     int
	axes      []gt.Variation
	color     bool
	shapeOnly bool
	once      sync.Once
	parsed    *gt.Font
}

func (s *fontSource) load() *gt.Font {
	if s == nil {
		return nil
	}
	s.once.Do(func() {
		faces, err := gt.ParseTTC(bytes.NewReader(s.data))
		if err == nil && s.index < len(faces) {
			s.parsed = faces[s.index].Font
		}
	})
	return s.parsed
}

func (s *fontSource) open(size int) *gt.Face {
	font := s.load()
	if font == nil {
		return nil
	}
	f := gt.NewFace(font)
	if len(s.axes) > 0 {
		f.SetVariations(s.axes)
	}
	f.SetPpem(uint16(size), uint16(size))
	return f
}

type shapeCache struct {
	native      font.Face
	faces       []*gt.Face
	shaper      shaping.HarfbuzzShaper
	lines       map[string]*shapedLine
	bytes       int
	glyphs      map[glyphKey]glyph
	rasterBytes int
}

type glyphKey struct {
	face *gt.Face
	id   gt.GID
}

type positionedGlyph struct {
	native rune
	key    glyphKey
	at     int
	x, y   float32
}

// Logical byte ranges, with physical coordinates in pixels. RTL cells
// start on the right. Several graphemes can share a ligature glyph.
type textCell struct {
	start, end   int
	from, to     float32
	continuation bool
}

type shapedLine struct {
	glyphs []positionedGlyph
	cells  []textCell
	visual []int
	stops  []int
	width  float32
}

func (s *shapeCache) close() {
	for _, g := range s.glyphs {
		if g.texture != nil {
			g.texture.Destroy()
		}
	}
}

func (s *shapeCache) ResolveFace(r rune) *gt.Face {
	for _, f := range s.faces {
		if _, ok := f.NominalGlyph(r); ok {
			return f
		}
	}
	return s.faces[0]
}

// Keep a combining sequence together when a later fallback covers the
// entire cluster. A single font map lookup per code point would separate
// a missing mark from its base, destroying GPOS positioning.
func (s *shapeCache) clusterFace(rs []rune) *gt.Face {
	if len(s.faces) == 1 {
		return s.faces[0]
	}
next:
	for _, f := range s.faces {
		for _, r := range rs {
			if r == 0xfe0f || r == 0xfe0e || unicode.Is(unicode.Cf, r) {
				continue
			}
			if _, ok := f.NominalGlyph(r); !ok {
				continue next
			}
		}
		return f
	}
	return s.ResolveFace(rs[0])
}

func (c *textCache) needsShape(text string) bool {
	if c.source == nil || text == "" {
		return false
	}
	if len(c.source.axes) > 0 || c.source.shapeOnly || c.stack != nil && c.stack.shapeOnly {
		return true
	}
	// U+0300 starts the combining diacritics block. Preserve the hinted
	// Latin path and platform fallback for individual simple symbols.
	for i := 0; i < len(text); i++ {
		if text[i] < 0xcc {
			continue
		}
		ch, n := utf8.DecodeRuneInString(text[i:])
		if ch >= 0x1f300 && ch <= 0x1faff && !(ch >= 0x1f3fb && ch <= 0x1f3ff) && !c.source.color && (c.stack == nil || !c.stack.color) {
			i += n - 1
			continue
		}
		if ch < 0x2000 || ch >= 0x2e80 || ch >= 0x200c && ch <= 0x200f || ch >= 0x202a && ch <= 0x202e || ch >= 0x2066 && ch <= 0x2069 || ch >= 0x20d0 && ch <= 0x20ff {
			return true
		}
		i += n - 1
	}
	return false
}

func (c *textCache) shaped(text string) *shapedLine {
	if !c.needsShape(text) {
		return nil
	}
	if c.layout == nil {
		s := &shapeCache{lines: make(map[string]*shapedLine), glyphs: make(map[glyphKey]glyph)}
		if platformFont != nil {
			s.native = c.face
		}
		if c.stack == nil {
			if f := c.source.open(c.size); f != nil {
				s.faces = append(s.faces, f)
			}
		} else {
			for _, t := range c.stack.faces {
				if f := t.source.open(c.size); f != nil {
					s.faces = append(s.faces, f)
				}
			}
		}
		c.layout = s
	}
	s := c.layout
	if len(s.faces) == 0 {
		return nil
	}
	if l := s.lines[text]; l != nil {
		return l
	}
	l := s.shape(text, c.size, nil)
	// Clone a key so a short visible substring never retains its document.
	if len(text) <= 64<<10 {
		if len(s.lines) >= 256 || s.bytes+len(text) > 128<<10 {
			clear(s.lines)
			s.bytes = 0
		}
		s.lines[strings.Clone(text)] = l
		s.bytes += len(text)
	}
	return l
}

func baseDirection(runes []rune) di.Direction {
	for _, r := range runes {
		p, _ := bidi.LookupRune(r)
		switch p.Class() {
		case bidi.L:
			return di.DirectionLTR
		case bidi.R, bidi.AL:
			return di.DirectionRTL
		}
	}
	return di.DirectionLTR
}

func paragraphLevels(runes []rune) []ubidi.Level {
	var para ubidi.Paragraph
	order := para.Segment(runes, ubidi.LeftToRight)
	levels := make([]ubidi.Level, len(runes))
	start := 0
	for i := 0; i < order.NumRuns(); i++ {
		run := order.Run(i)
		for ; start < run.End; start++ {
			levels[start] = run.Level
		}
	}
	return levels
}

func (s *shapeCache) shape(text string, size int, levels []ubidi.Level) *shapedLine {
	runes := []rune(text)
	dir := baseDirection(runes)
	var split shaping.Segmenter
	inputs := split.Split(shaping.Input{Text: runes, RunEnd: len(runes), Size: fixed.I(size), Direction: dir}, s)
	if levels == nil && len(inputs) > 1 {
		levels = paragraphLevels(runes)
	}
	l := new(shapedLine)
	var seg segmenter.Segmenter
	seg.Init(runes)
	cellOf := make([]int, len(runes))
	offsets := make([]int, 0, len(runes)+1)
	for i := range text {
		offsets = append(offsets, i)
	}
	offsets = append(offsets, len(text))
	it := seg.GraphemeIterator()
	var parts []shaping.Input
	part := 0
	for it.Next() {
		g := it.Grapheme()
		end := g.Offset + len(g.Text)
		for part+1 < len(inputs) && inputs[part].RunEnd <= g.Offset {
			part++
		}
		in := inputs[part]
		in.RunStart, in.RunEnd = g.Offset, end
		if levels != nil {
			in.Direction = di.DirectionLTR
			if levels[g.Offset]%2 != 0 {
				in.Direction = di.DirectionRTL
			}
		}
		if len(g.Text) > 1 {
			in.Face = s.clusterFace(g.Text)
		}
		if n := len(parts); n > 0 && parts[n-1].Face == in.Face && parts[n-1].Script == in.Script && parts[n-1].Direction == in.Direction && (levels == nil || levels[parts[n-1].RunStart] == levels[g.Offset]) {
			parts[n-1].RunEnd = end
		} else {
			parts = append(parts, in)
		}
		for j := g.Offset; j < end; j++ {
			cellOf[j] = len(l.cells)
		}
		l.cells = append(l.cells, textCell{start: offsets[g.Offset], end: offsets[end]})
	}
	runs := s.visualRuns(parts, levels)
	seen := make([]bool, len(l.cells))
	var pen fixed.Int26_6
	for _, run := range runs {
		rtl := run.Direction == di.DirectionRTL
		for i := 0; i < len(run.Glyphs); {
			g := run.Glyphs[i]
			at := g.TextIndex()
			left := float32(pen) / 64
			for i < len(run.Glyphs) && run.Glyphs[i].TextIndex() == at {
				v := run.Glyphs[i]
				p := positionedGlyph{key: glyphKey{run.Face, v.GlyphID}, at: offsets[at], x: float32(pen+v.XOffset) / 64, y: -float32(v.YOffset) / 64}
				if v.GlyphID == 0 && s.native != nil {
					if adv, ok := s.native.GlyphAdvance(runes[at]); ok {
						p.native = runes[at]
						v.Advance = adv
					}
				}
				l.glyphs = append(l.glyphs, p)
				pen += v.Advance
				i++
			}
			first, last := cellOf[at], cellOf[at+max(1, g.RunesCount())-1]
			step := (float32(pen)/64 - left) / float32(last-first+1)
			for k := first; k <= last; k++ {
				idx := k
				if rtl {
					idx = last - (k - first)
				}
				cell := &l.cells[idx]
				if idx > first {
					cell.continuation = true
				}
				if !seen[idx] {
					l.visual = append(l.visual, idx)
					seen[idx] = true
					if rtl {
						cell.to = left
					} else {
						cell.from = left
					}
				}
				left += step
				if rtl {
					cell.from = left
				} else {
					cell.to = left
				}
			}
		}
	}
	l.width = float32(pen) / 64
	// At a bidi boundary two logical positions can share a coordinate.
	// Retain both so arrow traversal remains reversible.
	l.stops = make([]int, len(l.cells)+1)
	for i := range l.stops {
		l.stops[i] = i
	}
	if !sort.IntsAreSorted(l.visual) || dir == di.DirectionRTL || l.cells[len(l.cells)-1].from > l.cells[len(l.cells)-1].to {
		xAt := func(i int) float32 {
			if i == len(l.cells) {
				return l.cells[i-1].to
			}
			return l.cells[i].from
		}
		slices.SortStableFunc(l.stops, func(a, b int) int {
			x, y := xAt(a), xAt(b)
			if x < y {
				return -1
			}
			if x > y {
				return 1
			}
			return 0
		})
	}
	for i, k := range l.stops {
		if k == len(l.cells) {
			l.stops[i] = len(text)
		} else {
			l.stops[i] = l.cells[k].start
		}
	}
	return l
}

func (s *shapeCache) visualRuns(parts []shaping.Input, context []ubidi.Level) []shaping.Output {
	runs := make([]shaping.Output, len(parts))
	for i, in := range parts {
		runs[i] = s.shaper.Shape(in)
	}
	if len(parts) < 2 {
		return runs
	}
	// UAX #9 L2: direction alone loses the difference between level 0
	// Latin and level 2 numbers embedded in a level 1 Arabic/Hebrew run.
	levels := make([]int, len(parts))
	highest := 0
	for i, in := range parts {
		if context != nil {
			levels[i] = int(context[in.RunStart])
		} else if in.Direction == di.DirectionRTL {
			levels[i] = 1
		}
		highest = max(highest, levels[i])
	}
	for level := highest; level > 0; level-- {
		for i := 0; i < len(runs); {
			if levels[i] < level {
				i++
				continue
			}
			end := i + 1
			for end < len(runs) && levels[end] >= level {
				end++
			}
			slices.Reverse(runs[i:end])
			slices.Reverse(levels[i:end])
			i = end
		}
	}
	return runs
}

func (l *shapedLine) caret(at int) float32 {
	i := sort.Search(len(l.cells), func(i int) bool { return l.cells[i].end > at })
	if i < len(l.cells) {
		return l.cells[i].from
	}
	return l.cells[len(l.cells)-1].to
}

func (l *shapedLine) hit(x, fraction float32) int {
	last := 0
	for _, i := range l.visual {
		c := l.cells[i]
		lo, hi := c.from, c.to
		start, end := c.start, c.end
		if lo > hi {
			lo, hi = hi, lo
			start, end = end, start
		}
		if x < hi {
			if fraction == 1 {
				return c.start
			}
			if x < lo+(hi-lo)*fraction {
				return start
			}
			return end
		}
		last = end
	}
	return last
}

// fit consumes logical text, independently of the visual order of runs.
func (l *shapedLine) fit(start int, pixels float32) int {
	i := sort.Search(len(l.cells), func(i int) bool { return l.cells[i].start >= start })
	breakAt := start
	for _, c := range l.cells[i:] {
		if !c.continuation {
			breakAt = c.start
		}
		pixels -= max(c.from-c.to, c.to-c.from)
		if pixels < 0 {
			return breakAt - start
		}
	}
	return l.cells[len(l.cells)-1].end - start
}

func (l *shapedLine) firstCluster(start int) int {
	i := sort.Search(len(l.cells), func(i int) bool { return l.cells[i].start >= start })
	for i+1 < len(l.cells) && l.cells[i+1].continuation {
		i++
	}
	return l.cells[i].end - start
}

func (c *textCache) fit(text string, width, scale float32) int {
	if l := c.shaped(text); l != nil {
		return l.fit(0, width*scale)
	}
	return c.simpleAdvance(text, width, scale, 1)
}

func (s *selection) visualMove(c *textCache, line string, start int, e action) bool {
	if e.key != keyLeft && e.key != keyRight || c == nil {
		return false
	}
	return s.moveShaped(c.shaped(line), start, start+len(line), e, "")
}

func (s *selection) moveShaped(l *shapedLine, start, end int, e action, document string) bool {
	if l == nil {
		return false
	}
	x := l.caret(s.cursor - start)
	target := s.cursor
	if !e.shift && s.anchor != s.cursor && s.anchor >= start && s.anchor <= end {
		if (l.caret(s.anchor-start) < x) == (e.key == keyLeft) {
			target = s.anchor
		}
	} else {
		i := slices.Index(l.stops, s.cursor-start)
		if e.key == keyLeft {
			i--
		} else {
			i++
		}
		if i < 0 || i >= len(l.stops) {
			switch {
			case target == start && start > 0 && len(document) >= start:
				target = previousCluster(document, start)
			case target == end && end < len(document):
				target = nextCluster(document, end)
			default:
				return true
			}
		} else {
			target = start + l.stops[i]
		}
	}
	s.cursor = target
	if !e.shift {
		s.anchor = target
	}
	return true
}

// TextSelectionX visits the visual intervals covered by a logical selection.
// Mixed-direction text can yield multiple disjoint intervals.
func (u *UI) TextSelectionX(line string, anchor, cursor int, paint func(left, right float32), style ...LabelStyle) {
	if !u.canDraw() || paint == nil {
		return
	}
	body := *u
	body.Theme.FontSize = positive(styled(u.styles().Label, style).FontSize, u.Theme.FontSize)
	c := body.typeface()
	lo, hi := clusterFloor(line, min(anchor, cursor)), clusterFloor(line, max(anchor, cursor))
	if lo == hi {
		return
	}
	if l := c.shaped(line); l != nil {
		l.ranges(lo, hi, u.scale, paint)
		return
	}
	paint(c.width(line[:lo], u.scale), c.width(line[:hi], u.scale))
}

func (l *shapedLine) ranges(lo, hi int, scale float32, paint func(float32, float32)) {
	var left, right float32
	for _, i := range l.visual {
		c := l.cells[i]
		if c.end <= lo || c.start >= hi {
			continue
		}
		x, y := min(c.from, c.to), max(c.from, c.to)
		if x > right && right > left {
			paint(left/scale, right/scale)
			left = right
		}
		if left == right {
			left = x
		}
		right = y
	}
	if right > left {
		paint(left/scale, right/scale)
	}
}

func (c *textCache) caretAt(line string, at int, scale float32) float32 {
	if l := c.shaped(line); l != nil {
		return l.caret(at) / scale
	}
	return c.width(line[:at], scale)
}

// TextCaretX maps a logical UTF-8 byte position to a visual caret in one
// line. Use the complete line, including text after the caret.
func (u *UI) TextCaretX(line string, at int, style ...LabelStyle) float32 {
	if !u.canDraw() {
		return 0
	}
	body := *u
	body.Theme.FontSize = positive(styled(u.styles().Label, style).FontSize, u.Theme.FontSize)
	return body.typeface().caretAt(line, clusterFloor(line, at), u.scale)
}
