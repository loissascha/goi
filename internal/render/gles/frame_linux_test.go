//go:build !android && !sdl3

package gles

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"testing"

	"github.com/loissascha/goi/internal/render"
)

func TestLayerAlpha(t *testing.T) {
	d := openTestGPU(t)
	defer d.Close()
	var enc render.Encoder
	var h render.History
	enc.ResetAtlas()
	enc.Begin(8, 4, 1)
	enc.Clear()
	enc.ClearVideo(enc.Frame.Bounds)
	enc.SetDrawColor(255, 0, 0, 128)
	enc.RenderFillRect(&render.Rect{X: 1, Y: 1, W: 4, H: 2})
	if _, err := d.Render(&enc.Frame, &h); err != nil {
		t.Fatal(err)
	}
	if got := enc.Frame.Pixels.RGBAAt(0, 0); got != (color.RGBA{}) {
		t.Fatal(got)
	}
	if got := enc.Frame.Pixels.RGBAAt(2, 1); got != (color.RGBA{R: 128, A: 128}) {
		t.Fatal(got)
	}
}

func TestPresentationReadback(t *testing.T) {
	d := openTestGPU(t)
	var enc render.Encoder
	var h render.History
	defer d.Close()
	enc.ResetAtlas()
	for i := range 3 {
		enc.Begin(31, 17, 1)
		enc.SetDrawColor(31, 50, 207, 255)
		enc.Clear()
		enc.SetDrawColor(15, 100, 23, 255)
		enc.RenderFillRect(&render.Rect{X: float32(2 + min(i, 1)), Y: 5, W: 2, H: 1})
		damage, err := d.RenderSurface(&enc.Frame, &h)
		if err != nil || enc.Frame.Pixels != nil || (i == 2) != damage.Empty() {
			t.Fatalf("frame %d damage=%v err=%v", i, damage, err)
		}
	}
	// Simulate an expose after an unchanged frame. Exercise native BGRA
	// when supported, then force in-place conversion of odd length rows.
	for _, native := range []bool{d.readBGRA, false} {
		d.readBGRA = native
		buf := bytes.Repeat([]byte{199}, 32)
		if err := d.ReadPixels(image.Rect(2, 5, 5, 7), buf, 16, true); err != nil {
			t.Fatal(err)
		}
		want := []byte{207, 50, 31, 255, 23, 100, 15, 255, 23, 100, 15, 255, 199, 199, 199, 199,
			207, 50, 31, 255, 207, 50, 31, 255, 207, 50, 31, 255, 199, 199, 199, 199}
		if !bytes.Equal(buf, want) {
			t.Fatalf("native=%v: %v", native, buf)
		}
	}
}

// Measure upload submission separately from atlas placement and presentation.
// The driver may complete queued work asynchronously.
func BenchmarkGLESImageUpload(b *testing.B) {
	for _, region := range []image.Rectangle{image.Rect(0, 0, 800, 640), image.Rect(64, 64, 192, 192)} {
		b.Run(fmt.Sprintf("%dx%d", region.Dx(), region.Dy()), func(b *testing.B) {
			d := openTestGPU(b)
			defer d.Close()
			a := image.NewRGBA(image.Rect(0, 0, 1024, 1024))
			if err := d.Begin(a.Rect, a.Rect, 0, 0, 0, nil, a); err != nil {
				b.Fatal(err)
			}
			b.SetBytes(int64(region.Dx() * region.Dy() * 4))
			for b.Loop() {
				a.Pix[a.PixOffset(region.Min.X, region.Min.Y)]++
				d.uploadRegion(a, region)
			}
			if err := d.check(); err != nil {
				b.Fatal(err)
			}
		})
	}
}

func BenchmarkGLESUploadSource(b *testing.B) {
	r := image.Rect(0, 0, 1920, 1080)
	dst := make([]byte, r.Dx()*r.Dy()*4)
	for _, direct := range []bool{false, true} {
		b.Run(fmt.Sprintf("direct=%v", direct), func(b *testing.B) {
			d := openTestGPU(b)
			defer d.Close()
			if err := d.Begin(r, r, .4, .3, .2, nil, nil); err != nil {
				b.Fatal(err)
			}
			src := image.NewRGBA(r)
			for b.Loop() {
				if direct {
					if err := d.ReadPixels(r, dst, 4*r.Dx(), true); err != nil {
						b.Fatal(err)
					}
				} else {
					if err := d.Read(src, r); err != nil {
						b.Fatal(err)
					}
					render.CopyBGRA(dst, src.Pix)
				}
			}
		})
	}
}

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

func TestGLESConcurrentDevices(t *testing.T) {
	for cycle := range 2 {
		t.Run(fmt.Sprintf("cycle%d", cycle), func(t *testing.T) {
			d := openTestGPU(t)
			defer d.Close()
			for i := range 3 {
				// Run starts a separate goroutine while Open keeps this
				// one pinned. The peer closes before we resize.
				t.Run(fmt.Sprintf("peer%d", i), func(t *testing.T) {
					peer := openTestGPU(t)
					defer peer.Close()
					if peer.display != d.display {
						t.Fatal("expected a shared surfaceless EGLDisplay")
					}
				})
				r := image.Rect(0, 0, 17+i, 9+i)
				if err := d.Begin(r, r, float32(i%2), 1, 0, nil, nil); err != nil {
					t.Fatal(err)
				}
				dst := image.NewRGBA(r)
				if err := d.Read(dst, r); err != nil {
					t.Fatal(err)
				}
				want := color.RGBA{R: uint8(i % 2 * 255), G: 255, A: 255}
				if got := dst.RGBAAt(r.Max.X-1, r.Max.Y-1); got != want {
					t.Fatalf("after peer %d closed: got %v, want %v", i, got, want)
				}
			}
		})
	}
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
		var update image.Rectangle
		if i == 3 {
			img.SetNRGBA(0, 0, color.NRGBA{R: 204, A: 255})
			update = img.Bounds()
		}
		previous, err = r.PlaceImage(img, previous, update)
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
