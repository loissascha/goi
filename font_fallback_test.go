package goi

import (
	"testing"

	"github.com/go-fonts/dejavu/dejavusans"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

func testFonts(t testing.TB) (primary, extra *Typeface) {
	t.Helper()
	primary, err := NewTypeface("Go Regular", goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	extra, err = NewTypeface("DejaVu Sans", dejavusans.TTF)
	if err != nil {
		t.Fatal(err)
	}
	return primary, extra
}

func TestFontFallbackOrder(t *testing.T) {
	a, b := testFonts(t)
	stack := a.WithFallbacks(nil, a, b.WithFallbacks(a), b)
	if len(stack.stack.faces) != 2 || stack.FaceFor('A') != a || b.WithFallbacks(a).FaceFor('A') != b {
		t.Fatal("stack order")
	}
	for _, ch := range "☂♞✓Աა😀" {
		if a.FaceFor(ch) != nil || stack.FaceFor(ch) != b {
			t.Errorf("%U: wrong font", ch)
		}
	}
	if stack.FaceFor('中') != nil || a.WithFallbacks(a, nil) != a || (*Typeface)(nil).FaceFor('A') != nil {
		t.Fatal("unexpected coverage")
	}
}

func TestFontFallbackMetrics(t *testing.T) {
	a, b := testFonts(t)
	stack := a.WithFallbacks(b)
	f, err := stack.stack.open(&opentype.FaceOptions{Size: 22, DPI: 72})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	faces := f.(*fallbackFace).faces
	for _, ch := range "A♞中😀" {
		want := faces[0]
		if stack.FaceFor(ch) == b {
			want = faces[1]
		}
		bounds, adv, ok := want.GlyphBounds(ch)
		if got, v, exists := f.GlyphBounds(ch); got != bounds || v != adv || exists != ok {
			t.Fatal("bounds", ch)
		}
		if v, exists := f.GlyphAdvance(ch); v != adv || exists != ok {
			t.Fatal("advance", ch)
		}
		if _, _, _, v, exists := f.Glyph(fixed.Point26_6{}, ch); v != adv || exists != ok {
			t.Fatal("glyph", ch, v, adv, exists, ok)
		}
	}
	if f.Kern('A', '♞') != 0 || f.Kern('♞', 'A') != 0 || f.Kern('A', 'V') != faces[0].Kern('A', 'V') {
		t.Fatal("kerning crossed font boundary")
	}
	for _, face := range faces {
		m, got := face.Metrics(), f.Metrics()
		if got.Ascent < m.Ascent || got.Descent < m.Descent || got.Height < m.Height {
			t.Fatal("metrics", got, m)
		}
	}
}
