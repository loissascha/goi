//go:build !sdl3

package software

import (
	"bytes"
	"image"
	"testing"

	"github.com/loissascha/goi/internal/render"
)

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
