package goi

import (
	"image"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// A stack contains only original, single-font faces, in lookup order.
type fontStack struct {
	faces            []*Typeface
	color, shapeOnly bool
}

// WithFallbacks returns a typeface that tries f first and then the supplied
// faces in order. Existing stacks are expanded; nil and repeated faces are
// ignored. Build once and reuse across frames. No input face is modified.
func (f *Typeface) WithFallbacks(extra ...*Typeface) *Typeface {
	var stack fontStack
	seen := make(map[*opentype.Font]bool)
	add := func(face *Typeface) {
		if face != nil && face.font != nil && !seen[face.font] {
			seen[face.font] = true
			stack.faces = append(stack.faces, face)
			stack.color = stack.color || face.source != nil && face.source.color
			stack.shapeOnly = stack.shapeOnly || face.source != nil && (len(face.source.axes) > 0 || face.source.shapeOnly && !face.source.color)
		}
	}
	for _, face := range append([]*Typeface{f}, extra...) {
		if face != nil && face.stack != nil {
			for _, child := range face.stack.faces {
				add(child)
			}
		} else {
			add(face)
		}
	}
	if len(stack.faces) == 0 {
		return nil
	}
	first := stack.faces[0]
	if len(stack.faces) == 1 {
		return first
	}
	return &Typeface{Name: first.Name, font: first.font, source: first.source, stack: &stack}
}

func (f *Typeface) covers(ch rune) bool {
	if f == nil || f.font == nil {
		return false
	}
	if f.source != nil && (f.source.color || f.source.shapeOnly) {
		if font := f.source.load(); font != nil {
			_, ok := font.NominalGlyph(ch)
			return ok
		}
	}
	id, err := f.font.GlyphIndex(nil, ch)
	return err == nil && id != 0
}

func (s *fontStack) index(ch rune) int {
	for i, face := range s.faces {
		if face.covers(ch) {
			return i
		}
	}
	return -1
}

// FaceFor returns the first original typeface with a glyph mapping for ch,
// or nil if missing. This checks one Unicode code point, not a shaped cluster.
func (f *Typeface) FaceFor(ch rune) *Typeface {
	if f != nil && f.stack != nil {
		if i := f.stack.index(ch); i >= 0 {
			return f.stack.faces[i]
		}
	} else if f.covers(ch) {
		return f
	}
	return nil
}

// Resolve at the font.Face boundary so drawing, text measurement, wrapping
// and editor caret positioning all use the same glyph and advance.
type fallbackFace struct {
	stack    *fontStack
	faces    []font.Face
	resolved map[rune]int
	metrics  font.Metrics
}

func (s *fontStack) open(opts *opentype.FaceOptions) (font.Face, error) {
	f := &fallbackFace{stack: s, resolved: make(map[rune]int)}
	for i, t := range s.faces {
		face, err := opentype.NewFace(t.font, opts)
		if err != nil {
			f.Close()
			return nil, err
		}
		f.faces = append(f.faces, face)
		m := face.Metrics()
		if i == 0 {
			f.metrics = m
		}
		f.metrics.Ascent = max(f.metrics.Ascent, m.Ascent)
		f.metrics.Descent = max(f.metrics.Descent, m.Descent)
		f.metrics.Height = max(f.metrics.Height, m.Height, f.metrics.Ascent+f.metrics.Descent)
	}
	return f, nil
}

func (f *fallbackFace) Close() error {
	for _, face := range f.faces {
		face.Close()
	}
	f.faces = nil
	f.resolved = nil
	return nil
}

func (f *fallbackFace) Metrics() font.Metrics { return f.metrics }

func (f *fallbackFace) lookup(ch rune) font.Face {
	i, ok := f.resolved[ch]
	if !ok {
		// Keep the primary font's .notdef glyph if every face misses.
		i = max(0, f.stack.index(ch))
		f.resolved[ch] = i
	}
	return f.faces[i]
}

func (f *fallbackFace) Glyph(dot fixed.Point26_6, ch rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	return f.lookup(ch).Glyph(dot, ch)
}

func (f *fallbackFace) GlyphBounds(ch rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	return f.lookup(ch).GlyphBounds(ch)
}

func (f *fallbackFace) GlyphAdvance(ch rune) (fixed.Int26_6, bool) {
	return f.lookup(ch).GlyphAdvance(ch)
}

func (f *fallbackFace) Kern(a, b rune) fixed.Int26_6 {
	face := f.lookup(a)
	if face != f.lookup(b) {
		return 0
	}
	return face.Kern(a, b)
}
