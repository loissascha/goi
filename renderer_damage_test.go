//go:build !sdl3 && ((linux && goiwayland) || (darwin && goicocoa))

package goi

import (
	"bytes"
	"image"
	"testing"

	"github.com/loissascha/goi/internal/render/software"
)

func benchmarkIncrementalFrame(b *testing.B) {
	render := func(_ *testing.B, r *Renderer) { software.Redraw(&r.frame, &r.history) }
	b.Run("progress", func(b *testing.B) { benchmarkFrames(b, render, true) })
	b.Run("unchanged", func(b *testing.B) { benchmarkFrames(b, render, false) })
}

func TestIncrementalMatchesFullRedraw(t *testing.T) {
	var r, full Renderer
	r.resetAtlas()
	for i := range 8 {
		r.begin(80, 60, 1)
		r.SetDrawColor(20, 80, 40, 120)
		r.RenderFillRect(&Rect{W: 80, H: 60})
		if i < 4 {
			r.SetDrawColor(255, 60, 70, 128)
			r.RenderFillRect(&Rect{X: float32(min(i, 1) * 20), Y: 10, W: 12, H: 12})
		}
		if i == 3 {
			r.SetClipRect(&clipRect{X: 25, Y: 5, W: 20, H: 20})
		}
		r.SetDrawColor(80, 40, 220, 150)
		r.RenderFillRect(&Rect{X: 5, Y: 15, W: 40, H: 10})
		if i == 6 {
			r.frame.Background.R = 1
		}
		if i == 7 {
			r.resetAtlas()
		}
		full.frame.Bounds, full.frame.Background, full.frame.Atlas = r.frame.Bounds, r.frame.Background, r.frame.Atlas
		full.frame.Vertices, full.frame.Batches = r.frame.Vertices, r.frame.Batches
		software.Rasterize(&full.frame)
		dirty := software.Redraw(&r.frame, &r.history)
		if !bytes.Equal(full.frame.Pixels.Pix, r.frame.Pixels.Pix) {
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
