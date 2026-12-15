//go:build goiwayland && !sdl3

package goi

import (
	"fmt"
	"image"
	"os"
	"testing"

	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/gles"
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

func openTestGPU(t testing.TB) *gles.Device {
	t.Helper()
	if os.Getenv("GOI_GLES_LIVE") != "1" {
		t.Skip("set GOI_GLES_LIVE=1 to exercise the local EGL driver")
	}
	d, err := gles.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Log(d.Name())
	return d
}

func TestGLESReadback(t *testing.T) {
	d := openTestGPU(t)
	defer d.Close()
	var r Renderer
	r.gpu = d
	r.resetAtlas()
	glyph, err := newGlyphTexture(&r, 2, 1, []byte{255, 255, 255, 0, 255, 255, 255, 255})
	if err != nil {
		t.Fatal(err)
	}
	glyph.tint = FloatColor{G: 1, A: 1}
	for i, width := range []int{32, 32, 32, 57, 32} {
		r.begin(width, 16, 1)
		r.SetDrawColor(0, 0, 255, 255)
		r.Clear()
		r.SetClipRect(&clipRect{X: 4, Y: 2, W: 10, H: 8})
		r.SetDrawColor(255, 0, 0, 128)
		x := float32(2)
		if i > 0 {
			x = 6
		}
		r.RenderFillRect(&Rect{X: x, Y: 1, W: 6, H: 4})
		r.RenderTexture(glyph, nil, &Rect{X: 8, Y: 7, W: 2, H: 1})
		dirty, err := r.gpu.Render(&r.frame, &r.history)
		if err != nil {
			t.Fatal(err)
		}
		if i == 1 && dirty != image.Rect(4, 2, 12, 5) || (i == 2) != dirty.Empty() {
			t.Fatalf("frame %d: unexpected damage %v", i, dirty)
		}
		for y := range 16 {
			for col := range width {
				want := Color{B: 255, A: 255}
				if image.Pt(col, y).In(image.Rect(max(4, int(x)), 2, int(x)+6, 5)) {
					want = Color{R: 128, B: 127, A: 255}
				}
				if col == 9 && y == 7 {
					want = Color{G: 255, A: 255}
				}
				if got := Color(r.frame.Pixels.RGBAAt(col, y)); got != want {
					t.Fatalf("frame %d pixel (%d,%d) got %v want %v", i, col, y, got, want)
				}
			}
		}
	}
}

func BenchmarkGLESFrame(b *testing.B) {
	for _, mode := range []string{"full", "progress"} {
		b.Run(mode, func(b *testing.B) {
			benchmarkFrames(b, func(b *testing.B, r *Renderer) {
				if r.gpu == nil {
					r.gpu = openTestGPU(b)
					b.Cleanup(r.gpu.Close)
				}
				if mode == "full" {
					r.history = render.History{}
				}
				if _, err := r.gpu.Render(&r.frame, &r.history); err != nil {
					b.Fatal(err)
				}
			}, true)
		})
	}
}
