package goi

import (
	"os"
	"strings"
	"testing"

	"github.com/go-fonts/dejavu/dejavusans"
)

func TestGraphemeEdits(t *testing.T) {
	for _, g := range []string{"e\u0301", "👍🏽", "🇩🇪", "👨‍👩‍👧‍👦", "🏳️‍🌈", "क्‍ष"} {
		text := "a" + g + "b"
		s := selection{anchor: 1, cursor: 1}
		s.edit(&text, action{key: keyRight}, nil, true)
		if s.cursor != 1+len(g) {
			t.Errorf("%q right: %d", g, s.cursor)
			continue
		}
		s.edit(&text, action{key: keyLeft, shift: true}, nil, true)
		if s.cursor != 1 || s.anchor != 1+len(g) {
			t.Fatalf("%q shift-left: %+v", g, s)
		}
		s.edit(&text, action{key: keyDelete}, nil, true)
		if text != "ab" {
			t.Fatal(text)
		}
		for _, back := range []bool{false, true} {
			text = "a" + g + "b"
			e := action{key: keyDelete}
			s = selection{cursor: 1, anchor: 1}
			if back {
				s.cursor += len(g)
				s.anchor = s.cursor
				e.key = keyBackspace
			}
			s.edit(&text, e, nil, true)
			if text != "ab" || s.cursor != 1 {
				t.Errorf("%q back=%v: %q %+v", g, back, text, s)
			}
		}
	}
}

func TestShapedGeometry(t *testing.T) {
	c, err := newTextCache(dejavusans.TTF)
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	if err = c.resize(30); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"e\u0301", "سلام", "שלום", "abc אבג 123", "👨‍👩‍👧‍👦", "🇩🇪", "नमस्ते"} {
		l := c.shaped(text)
		if l == nil || l.width <= 0 || len(l.visual) != len(l.cells) {
			t.Fatalf("%s: %+v", text, l)
		}
		for _, cell := range l.cells {
			if cell.from == cell.to {
				continue
			}
			for _, scale := range []float32{1, 1.25, 2} {
				at := c.indexAt(text, (cell.from*0.75+cell.to*0.25)/scale, scale)
				if at != cell.start {
					t.Fatalf("%q hit %d want %d", text, at, cell.start)
				}
			}
		}
		if c.shaped(text) != l {
			t.Fatal("cache miss")
		}
	}
	if l := c.shaped("سلام"); len(l.glyphs) >= 4 || l.caret(0) != l.width || l.caret(len("سلام")) != 0 {
		t.Fatalf("Arabic shaping: %+v", l)
	}
	if l := c.shaped("e\u0301"); len(l.cells) != 1 || len(l.glyphs) != 1 {
		t.Fatalf("combining: %+v", l)
	}
	l := c.shaped("abc אבג")
	n := 0
	l.ranges(0, len("abc א"), 1, func(a, b float32) {
		if b <= a {
			t.Fatal(a, b)
		}
		n++
	})
	if n != 2 {
		t.Fatal("expected disjoint mixed direction selection", n)
	}
	for i := 1; i < 300; i++ {
		c.shaped(strings.Repeat("א", i))
	}
	if c.layout.bytes > 128<<10 || len(c.layout.lines) > 256 {
		t.Fatal("unbounded cache")
	}
}

func TestSystemTypography(t *testing.T) {
	if os.Getenv("GOI_TEST_FONTS") == "" {
		t.Skip("set GOI_TEST_FONTS to scan installed fonts")
	}
	catalog, err := SystemFonts()
	if err != nil {
		t.Fatal(err)
	}
	t.Log(len(catalog.Families()), "families")
	if _, err := catalog.Load("sans-serif", 400, false); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.Load("GoiMissingFamily", 400, false); err == nil {
		t.Fatal("unknown family")
	}
	if f, err := catalog.Load("Noto Color Emoji", 400, false); err == nil {
		c := textCache{font: f.font, source: f.source}
		defer c.close()
		if err := c.resize(26); err != nil {
			t.Fatal(err)
		}
		l := c.shaped("👨‍👩‍👧‍👦")
		if len(l.glyphs) != 1 {
			t.Fatalf("emoji: %+v", l)
		}
		g, err := c.shapedGlyph(nil, l.glyphs[0].key)
		if err != nil || g.color == nil {
			t.Fatal("no PNG emoji", err)
		}
	}
}

func TestClusterLimitsAndWords(t *testing.T) {
	var s selection
	text := ""
	s.fieldEdit(&text, action{text: "a👍🏽"}, nil, false, false, 2)
	if text != "a" {
		t.Fatal(text)
	}
	text = "e\u0301"
	s = selection{anchor: len(text), cursor: len(text)}
	surroundingDelete{before: 1}.apply(&text, &s)
	if text != "" {
		t.Fatal(text)
	}
	text = "l’été, 3.14"
	if got := wordBoundary(text, 0, true); got != len("l’été") {
		t.Fatal(got)
	}
	if got := wordBoundary(text, len(text), false); got != len("l’été, ") {
		t.Fatal(got)
	}
}

func TestTypographyAxes(t *testing.T) {
	if _, err := NewTypeface("invalid", []byte("CBDT")); err == nil {
		t.Fatal("corrupt font accepted")
	}
	f, err := NewTypeface("test", dejavusans.TTF)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WithAxes(map[string]float32{"bad": 1}); err == nil {
		t.Fatal("invalid axis accepted")
	}
	if f.WithFallbacks(f, nil) != f {
		t.Fatal("duplicate face")
	}
	path := os.Getenv("GOI_VARIABLE_FONT")
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err = NewTypeface("variable", data)
	if err != nil {
		t.Fatal(err)
	}
	var widths []float32
	for _, weight := range []float32{100, 900} {
		v, err := f.WithAxes(map[string]float32{"wght": weight})
		if err != nil {
			t.Fatal(err)
		}
		c := textCache{font: v.font, source: v.source}
		if err := c.resize(30); err != nil {
			t.Fatal(err)
		}
		widths = append(widths, c.width("ABC abc", 1))
		c.close()
	}
	if widths[0] == widths[1] {
		t.Fatalf("expected variable advances %v", widths)
	}
}

func TestShapedWrappingAndArrows(t *testing.T) {
	c, err := newTextCache(dejavusans.TTF)
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	if err := c.resize(24); err != nil {
		t.Fatal(err)
	}
	u := UI{frameState: &frameState{font: c, scale: 1}}
	for _, text := range []string{"لا", "👍🏽", "🇩🇪", "e\u0301"} {
		if lines := u.wrap(text, 1); len(lines) != 1 {
			t.Fatalf("split %q: %v", text, lines)
		}
	}
	text := "abc אבג 123"
	rtl := "سلام\nhello"
	edge := selection{anchor: len("سلام"), cursor: len("سلام")}
	edge.moveInParagraph(c, rtl, action{key: keyLeft})
	if edge.cursor != len("سلام\n") {
		t.Fatal("RTL newline", edge)
	}
	l := c.shaped(text)
	s := selection{}
	for _, k := range l.stops[1:] {
		s.visualMove(c, text, 0, action{key: keyRight})
		if s.cursor != k {
			t.Fatal(s, k)
		}
	}
	for i := len(l.stops) - 2; i >= 0; i-- {
		s.visualMove(c, text, 0, action{key: keyLeft})
		if s.cursor != l.stops[i] {
			t.Fatal(s, i)
		}
	}
}
