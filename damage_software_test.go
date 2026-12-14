//go:build !sdl3 && ((linux && goiwayland) || (darwin && goicocoa))

package goi

import (
	"bytes"
	"image"
	"testing"
)

func benchmarkIncrementalFrame(b *testing.B) {
	render := func(_ *testing.B, r *Renderer) { r.history.render(r) }
	b.Run("progress", func(b *testing.B) { benchmarkFrames(b, render, true) })
	b.Run("unchanged", func(b *testing.B) { benchmarkFrames(b, render, false) })
}

func TestIncrementalMatchesFullRedraw(t *testing.T) {
	var r, full Renderer
	r.atlas.reset()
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
			r.background.R = 1
		}
		if i == 7 {
			r.atlas.reset()
		}
		full.bounds, full.background, full.atlas = r.bounds, r.background, r.atlas
		full.vertices, full.batches = r.vertices, r.batches
		full.rasterize()
		dirty := r.history.render(&r)
		if !bytes.Equal(full.pixels.Pix, r.pixels.Pix) {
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
