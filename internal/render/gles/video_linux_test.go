//go:build !android && !sdl3

package gles

import (
	"image"
	"image/color"
	"testing"

	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/software"
)

func TestTransparentVideoLayer(t *testing.T) {
	d := openTestGPU(t)
	defer d.Close()
	var enc render.Encoder
	var history render.History
	enc.ResetAtlas()
	enc.Begin(16, 8, 1)
	enc.SetDrawColor(0, 0, 255, 255)
	enc.Clear()
	enc.ClearVideo(image.Rect(3, 1, 13, 7))
	enc.SetDrawColor(255, 0, 0, 128)
	enc.RenderFillRect(&render.Rect{X: 6, Y: 2, W: 3, H: 3})
	if _, err := d.Render(&enc.Frame, &history); err != nil {
		t.Fatal(err)
	}
	p := enc.Frame.Pixels
	if p.RGBAAt(4, 3) != (color.RGBA{}) || p.RGBAAt(7, 3) != (color.RGBA{R: 128, A: 128}) ||
		p.RGBAAt(2, 3) != (color.RGBA{B: 255, A: 255}) {
		t.Fatal("video clear or premultiplied overlay lost")
	}
}

func TestVideoComposition(t *testing.T) {
	for _, name := range []string{"software", "gles"} {
		t.Run(name, func(t *testing.T) {
			var gpu *Device
			if name == "gles" {
				gpu = openTestGPU(t)
				defer gpu.Close()
			}
			var r render.Encoder
			var h render.History
			r.ResetAtlas()
			clip := image.Rect(4, 2, 12, 10)
			pic := image.NewRGBA(image.Rect(0, 0, 2, 1))
			pic.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
			for seq, green := range []uint8{255, 86, 86} {
				pic.SetRGBA(1, 0, color.RGBA{G: green, A: 255})
				r.Begin(16, 12, 1)
				r.SetDrawColor(0, 0, 255, 255)
				r.Clear()
				r.ClearVideo(clip)
				r.Frame.Video = render.VideoFrame{Pixels: pic, Box: image.Rect(0, 3, 12, 9), Sequence: uint64(min(seq, 1))}
				r.SetDrawColor(255, 0, 0, 128)
				r.RenderFillRect(&render.Rect{X: 10, Y: 5, W: 2, H: 2})
				var dirty image.Rectangle
				if gpu != nil {
					var err error
					dirty, err = gpu.Render(&r.Frame, &h)
					if err != nil {
						t.Fatal(err)
					}
				} else {
					dirty = software.Redraw(&r.Frame, &h)
				}
				if seq == 1 && dirty != clip || seq == 2 && !dirty.Empty() {
					t.Fatal(seq, dirty)
				}
				for pt, want := range map[image.Point]color.RGBA{
					{3, 5}: {B: 255, A: 255}, {10, 2}: {A: 255}, {9, 4}: {G: green, A: 255}, {11, 5}: {R: 128, G: green / 2, A: 255},
				} {
					if got := r.Frame.Pixels.RGBAAt(pt.X, pt.Y); got != want {
						t.Fatalf("%v: got %v want %v", pt, got, want)
					}
				}
			}
			if gpu != nil {
				r.Begin(16, 12, 1)
				if _, err := gpu.Render(&r.Frame, &h); err != nil || gpu.videoTexture != 0 {
					t.Fatal("video texture survived removal", err)
				}
			}
		})
	}
}
