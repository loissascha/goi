//go:build !sdl3

package software

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/loissascha/goi/internal/render"
)

func TestTranslucentFillMatchesBlend(t *testing.T) {
	row := image.NewRGBA(image.Rect(0, 0, 256, 1))
	for _, c := range []spanColor{
		{0, 1, .5, 1.0 / 255}, {.01, .7, .99, .5}, {1, 0, .2, 254.0 / 255},
		{1.1, -.2, .5, .3},
	} {
		for i := range row.Pix {
			row.Pix[i] = byte(i / 4)
		}
		want := bytes.Clone(row.Pix)
		for i := 0; i < len(want); i += 4 {
			c.blend(want[i:i+4], c.A)
		}
		c.fill(row, 0, 0, 256)
		if !bytes.Equal(row.Pix, want) {
			t.Fatalf("fill differs from per-pixel blending for %+v", c)
		}
	}
}

func TestSoftwareQuadCoverageAndGlyph(t *testing.T) {
	var r render.Encoder
	r.Begin(9, 8, 1)
	r.ResetAtlas()
	r.SetClipRect(&render.ClipRect{X: 2, Y: 1, W: 5, H: 6})
	r.SetDrawColor(255, 0, 0, 128)
	r.RenderFillRect(&render.Rect{X: 1.5, Y: 1.5, W: 5, H: 4})
	glyph, err := r.Glyph(3, 1, []byte{0, 0, 0, 0, 0, 0, 0, 128, 0, 0, 0, 255})
	if err != nil {
		t.Fatal(err)
	}
	tint := render.FloatColor{G: 1, A: 1}
	r.DrawGlyph(glyph, tint, render.Rect{X: 1, Y: 5, W: 3, H: 1})
	Rasterize(&r.Frame)
	for y := range 8 {
		for x := range 9 {
			got := r.Frame.Pixels.RGBAAt(x, y)
			want := color.NRGBA{A: 255}
			if image.Pt(x, y).In(image.Rect(2, 1, 6, 5)) {
				want.R = 128
			}
			if y == 5 && x == 2 {
				want.G = 128
			}
			if y == 5 && x == 3 {
				want.G = 255
			}
			if color.NRGBA(got) != want {
				t.Fatalf("(%d,%d) got %v want %v", x, y, got, want)
			}
		}
	}
	// Force the same geometry through individual trian
	want := bytes.Clone(r.Frame.Pixels.Pix)
	rasterizeTriangles(&r.Frame)
	if !bytes.Equal(want, r.Frame.Pixels.Pix) {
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
	Rasterize(f)
}

func TestNativeTranslucentQuad(t *testing.T) {
	r := &render.Encoder{}
	r.Begin(24, 16, 2)
	r.ResetAtlas()
	r.SetClipRect(&render.ClipRect{X: 2, Y: 2, W: 4, H: 4})
	r.SetDrawColor(255, 0, 0, 128)
	if err := r.RenderFillRect(&render.Rect{W: 8, H: 8}); err != nil {
		t.Fatal(err)
	}
	rasterizeTriangles(&r.Frame)
	// Each diagonal pixel must be covered exactly once, even with blending.
	for y := 0; y < 16; y++ {
		for x := 0; x < 24; x++ {
			want := uint8(0)
			if image.Pt(x, y).In(image.Rect(4, 4, 12, 12)) {
				want = 128
			}
			if got := r.Frame.Pixels.RGBAAt(x, y).R; got != want {
				t.Fatalf("pixel (%d,%d) red=%d want %d", x, y, got, want)
			}
		}
	}
}
