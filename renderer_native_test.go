//go:build !sdl3

package goi

import (
	"bytes"
	"image"
	"testing"
)

func TestSoftwareQuadCoverageAndGlyph(t *testing.T) {
	var r Renderer
	r.begin(9, 8, 1)
	r.atlas.reset()
	r.SetClipRect(&clipRect{X: 2, Y: 1, W: 5, H: 6})
	r.SetDrawColor(255, 0, 0, 128)
	r.RenderFillRect(&Rect{X: 1.5, Y: 1.5, W: 5, H: 4})
	glyph, err := newGlyphTexture(&r, 3, 1, []byte{0, 0, 0, 0, 0, 0, 0, 128, 0, 0, 0, 255})
	if err != nil {
		t.Fatal(err)
	}
	glyph.tint = FloatColor{G: 1, A: 1}
	r.RenderTexture(glyph, nil, &Rect{X: 1, Y: 5, W: 3, H: 1})
	r.rasterize()
	for y := range 8 {
		for x := range 9 {
			got := r.pixels.RGBAAt(x, y)
			want := Color{A: 255}
			if image.Pt(x, y).In(image.Rect(2, 1, 6, 5)) {
				want.R = 128
			}
			if y == 5 && x == 2 {
				want.G = 128
			}
			if y == 5 && x == 3 {
				want.G = 255
			}
			if Color(got) != want {
				t.Fatalf("(%d,%d) got %v want %v", x, y, got, want)
			}
		}
	}
	// Force the same geometry through individual triangles.
	want := bytes.Clone(r.pixels.Pix)
	r.batches = nil
	for i := 0; i < len(r.vertices); i += 3 {
		r.batches = append(r.batches, batch{r.clip, i, 3})
	}
	r.rasterize()
	if !bytes.Equal(want, r.pixels.Pix) {
		t.Fatal("quad and triangle coverage differ")
	}
}

func TestNativeTranslucentQuad(t *testing.T) {
	r := &Renderer{}
	r.begin(24, 16, 2)
	r.atlas.reset()
	r.pixels = image.NewRGBA(r.bounds)
	r.SetClipRect(&clipRect{X: 2, Y: 2, W: 4, H: 4})
	r.SetDrawColor(255, 0, 0, 128)
	if err := r.RenderFillRect(&Rect{W: 8, H: 8}); err != nil {
		t.Fatal(err)
	}
	for _, b := range r.batches {
		for i := b.first; i < b.first+b.count; i += 3 {
			r.triangle(b.clip, r.vertices[i], r.vertices[i+1], r.vertices[i+2])
		}
	}
	// Each diagonal pixel must be covered exactly once, even with blending.
	for y := 0; y < 16; y++ {
		for x := 0; x < 24; x++ {
			want := uint8(0)
			if image.Pt(x, y).In(image.Rect(4, 4, 12, 12)) {
				want = 128
			}
			if got := r.pixels.RGBAAt(x, y).R; got != want {
				t.Fatalf("pixel (%d,%d) red=%d want %d", x, y, got, want)
			}
		}
	}
}

func TestNativeGeometryRejectsInvalidIndices(t *testing.T) {
	r := &Renderer{}
	r.begin(80, 60, 1)
	if err := r.RenderGeometry(nil, make([]Vertex, 3), []int32{0, 1, 3}); err == nil {
		t.Fatal("accepted out-of-range index")
	}
	if len(r.vertices) != 0 || len(r.batches) != 0 {
		t.Fatal("invalid geometry left partial draw data")
	}
}
