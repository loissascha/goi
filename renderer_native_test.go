//go:build !sdl3

package goi

import (
	"bytes"
	"image"
	"testing"

	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/software"
)

func TestSoftwareQuadCoverageAndGlyph(t *testing.T) {
	var r Renderer
	r.begin(9, 8, 1)
	r.resetAtlas()
	r.SetClipRect(&clipRect{X: 2, Y: 1, W: 5, H: 6})
	r.SetDrawColor(255, 0, 0, 128)
	r.RenderFillRect(&Rect{X: 1.5, Y: 1.5, W: 5, H: 4})
	glyph, err := newGlyphTexture(&r, 3, 1, []byte{0, 0, 0, 0, 0, 0, 0, 128, 0, 0, 0, 255})
	if err != nil {
		t.Fatal(err)
	}
	glyph.tint = FloatColor{G: 1, A: 1}
	r.RenderTexture(glyph, nil, &Rect{X: 1, Y: 5, W: 3, H: 1})
	software.Rasterize(&r.frame)
	for y := range 8 {
		for x := range 9 {
			got := r.frame.Pixels.RGBAAt(x, y)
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
	want := bytes.Clone(r.frame.Pixels.Pix)
	rasterizeTriangles(&r.frame)
	if !bytes.Equal(want, r.frame.Pixels.Pix) {
		t.Fatal("quad and triangle coverage differ")
	}
}

func rasterizeTriangles(f *render.Frame) {
	batches := f.Batches
	f.Batches = nil
	for _, b := range batches {
		for i := b.First; i < b.First+b.Count; i += 3 {
			f.Batches = append(f.Batches, render.Batch{Clip: b.Clip, First: i, Count: 3})
		}
	}
	software.Rasterize(f)
}

func TestNativeTranslucentQuad(t *testing.T) {
	r := &Renderer{}
	r.begin(24, 16, 2)
	r.resetAtlas()
	r.SetClipRect(&clipRect{X: 2, Y: 2, W: 4, H: 4})
	r.SetDrawColor(255, 0, 0, 128)
	if err := r.RenderFillRect(&Rect{W: 8, H: 8}); err != nil {
		t.Fatal(err)
	}
	rasterizeTriangles(&r.frame)
	// Each diagonal pixel must be covered exactly once, even with blending.
	for y := 0; y < 16; y++ {
		for x := 0; x < 24; x++ {
			want := uint8(0)
			if image.Pt(x, y).In(image.Rect(4, 4, 12, 12)) {
				want = 128
			}
			if got := r.frame.Pixels.RGBAAt(x, y).R; got != want {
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
	if len(r.frame.Vertices) != 0 || len(r.frame.Batches) != 0 {
		t.Fatal("invalid geometry left partial draw data")
	}
}
