//go:build !sdl3

package goi

import (
	"image"
	"testing"
)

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
