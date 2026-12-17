//go:build (goiwayland || goix11) && !sdl3

package gles

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"testing"

	"github.com/loissascha/goi/internal/render"
)

// Measure repeated reads of an already-rendered image. This excludes the
// wait for new draws, so it is not additive with the full frame benchmark.
func BenchmarkGLESReadback(b *testing.B) {
	for _, height := range []int{1080, 2160} {
		b.Run(fmt.Sprintf("%dp", height), func(b *testing.B) {
			d := openTestGPU(b)
			defer d.Close()
			rect := image.Rect(0, 0, height*16/9, height)
			dst := image.NewRGBA(rect)
			if err := d.Begin(rect, rect, .2, .3, .4, nil, nil); err != nil {
				b.Fatal(err)
			}
			if err := d.Read(dst, rect); err != nil {
				b.Fatal(err)
			}
			b.SetBytes(int64(len(dst.Pix)))
			for b.Loop() {
				if err := d.Read(dst, rect); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func openTestGPU(t testing.TB) *Device {
	t.Helper()
	if os.Getenv("GOI_GLES_LIVE") != "1" {
		t.Skip("set GOI_GLES_LIVE=1 to exercise the local EGL driver")
	}
	d, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Log(d.Name())
	return d
}

func TestGLESReadback(t *testing.T) {
	d := openTestGPU(t)
	defer d.Close()
	var r render.Encoder
	var history render.History
	r.ResetAtlas()
	glyph, err := r.Glyph(2, 1, []byte{255, 255, 255, 0, 255, 255, 255, 255})
	if err != nil {
		t.Fatal(err)
	}
	tint := render.FloatColor{G: 1, A: 1}
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 33, G: 77, B: 123, A: 255})
	var previous image.Rectangle
	for i, width := range []int{32, 32, 32, 57, 32} {
		r.Begin(width, 16, 1)
		r.SetDrawColor(0, 0, 255, 255)
		r.Clear()
		r.SetClipRect(&render.ClipRect{X: 4, Y: 2, W: 10, H: 8})
		r.SetDrawColor(255, 0, 0, 128)
		x := float32(2)
		if i > 0 {
			x = 6
		}
		r.RenderFillRect(&render.Rect{X: x, Y: 1, W: 6, H: 4})
		r.DrawGlyph(glyph, tint, render.Rect{X: 8, Y: 7, W: 2, H: 1})
		previous, err = r.PlaceImage(img, previous)
		if err != nil {
			t.Fatal(err)
		}
		r.DrawImage(render.Rect{Y: 1, W: 1.0 / render.AtlasSize, H: 1.0 / render.AtlasSize}, render.FloatColor{R: 1, G: 1, B: 1, A: 1}, render.Rect{X: 5, Y: 8, W: 1, H: 1})
		dirty, err := d.Render(&r.Frame, &history)
		if err != nil {
			t.Fatal(err)
		}
		if i == 1 && dirty != image.Rect(4, 2, 12, 5) || (i == 2) != dirty.Empty() {
			t.Fatalf("frame %d: unexpected damage %v", i, dirty)
		}
		for y := range 16 {
			for col := range width {
				want := color.NRGBA{B: 255, A: 255}
				if image.Pt(col, y).In(image.Rect(max(4, int(x)), 2, int(x)+6, 5)) {
					want = color.NRGBA{R: 128, B: 127, A: 255}
				}
				if col == 9 && y == 7 {
					want = color.NRGBA{G: 255, A: 255}
				}
				if col == 5 && y == 8 {
					want = img.NRGBAAt(0, 0)
				}
				if got := color.NRGBA(r.Frame.Pixels.RGBAAt(col, y)); got != want {
					t.Fatalf("frame %d pixel (%d,%d) got %v want %v", i, col, y, got, want)
				}
			}
		}
	}
}
