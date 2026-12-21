//go:build !sdl3

package software

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/loissascha/goi/internal/render"
)

func TestVideoUnderlayDamage(t *testing.T) {
	var r render.Encoder
	var history render.History
	r.ResetAtlas()
	for _, x := range []int{1, 4, 0} {
		r.Begin(8, 4, 1)
		r.SetDrawColor(0, 0, 255, 255)
		r.RenderFillRect(&render.Rect{W: 8, H: 4})
		if x != 0 {
			r.Clip = image.Rect(x, 1, x+3, 3)
			r.ClearVideo(r.Frame.Bounds)
			r.SetDrawColor(255, 0, 0, 128)
			r.RenderFillRect(&render.Rect{X: float32(x), Y: 1, W: 1, H: 2})
		}
		Redraw(&r.Frame, &history)
		for i := range 8 {
			want := color.RGBA{B: 255, A: 255}
			if x != 0 && i >= x && i < x+3 {
				want = color.RGBA{}
				if i == x {
					want = color.RGBA{R: 128, A: 128}
				}
			}
			if got := r.Frame.Pixels.RGBAAt(i, 1); got != want {
				t.Fatalf("video x=%d pixel %d: %v, want %v", x, i, got, want)
			}
		}
	}
}

func TestReplacedImageDamageAndRepeatedRows(t *testing.T) {
	var r render.Encoder
	var history render.History
	r.ResetAtlas()
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	dst := image.Rect(4, 2, 2054, 6)
	for _, red := range []uint8{40, 180} {
		r.Begin(2060, 8, 1)
		r.SetDrawColor(0, 0, 255, 255)
		r.RenderFillRect(&render.Rect{W: 2060, H: 4})
		src.SetNRGBA(0, 0, color.NRGBA{R: red, A: 255})
		src.SetNRGBA(1, 0, color.NRGBA{R: red, A: 128})
		slot, err := r.PlaceImage(src, image.Rectangle{}, image.Rectangle{})
		if err != nil {
			t.Fatal(err)
		}
		uv := render.Rect{Y: float32(slot.Min.Y) / render.AtlasSize, W: 2.0 / render.AtlasSize, H: 1.0 / render.AtlasSize}
		if err := r.DrawImage(uv, render.FloatColor{R: 1, G: 1, B: 1, A: 1}, render.Rect{X: 4, Y: 2, W: 2050, H: 4}); err != nil {
			t.Fatal(err)
		}
		if dirty := Redraw(&r.Frame, &history); red == 180 && dirty != dst {
			t.Fatal(dirty)
		}
		for y := 2; y < 6; y++ {
			if got := r.Frame.Pixels.RGBAAt(1028, y); got != (color.RGBA{R: red, A: 255}) {
				t.Fatal(y, got)
			}
			var blue uint8
			if y < 4 {
				blue = 127
			}
			for _, x := range []int{1029, 2053} {
				if got := r.Frame.Pixels.RGBAAt(x, y); got != (color.RGBA{R: red / 2, B: blue, A: 255}) {
					t.Fatal(x, y, got)
				}
			}
		}
	}
}

func TestIncrementalMatchesFullRedraw(t *testing.T) {
	var history render.History
	var r, full render.Encoder
	r.ResetAtlas()
	for i := range 8 {
		r.Begin(80, 60, 1)
		r.SetDrawColor(20, 80, 40, 120)
		r.RenderFillRect(&render.Rect{W: 80, H: 60})
		if i < 4 {
			r.SetDrawColor(255, 60, 70, 128)
			r.RenderFillRect(&render.Rect{X: float32(min(i, 1) * 20), Y: 10, W: 12, H: 12})
		}
		if i == 3 {
			r.SetClipRect(&render.ClipRect{X: 25, Y: 5, W: 20, H: 20})
		}
		r.SetDrawColor(80, 40, 220, 150)
		r.RenderFillRect(&render.Rect{X: 5, Y: 15, W: 40, H: 10})
		if i == 6 {
			r.Frame.Background.R = 1
		}
		if i == 7 {
			r.ResetAtlas()
		}
		full.Frame.Bounds, full.Frame.Background, full.Frame.Atlas = r.Frame.Bounds, r.Frame.Background, r.Frame.Atlas
		full.Frame.Vertices, full.Frame.Batches = r.Frame.Vertices, r.Frame.Batches
		Rasterize(&full.Frame)
		dirty := Redraw(&r.Frame, &history)
		if !bytes.Equal(full.Frame.Pixels.Pix, r.Frame.Pixels.Pix) {
			t.Fatalf("frame %d: partial redraw %v differs", i, dirty)
		}
		if i == 1 && dirty != image.Rect(0, 10, 32, 22) {
			t.Fatalf("move damage %v", dirty)
		}
		if (i == 2 || i == 5) != dirty.Empty() {
			t.Fatalf("frame %d: damage %v", i, dirty)
		}
	}
}
