//go:build !ios && !sdl3 && !gogpu

package metal

import (
	"github.com/loissascha/goi/internal/backend/cocoa"
	"github.com/loissascha/goi/internal/render"
)

func Present(gpu *cocoa.Metal, r *render.Frame, h *render.History, scale float64) (bool, error) {
	// Each drawable is independent. Repaint all batches when something
	// changed; avoid obtaining a drawable at all for an identical frame.
	if h.Matches(r) {
		return false, nil
	}
	c := r.Background
	frame := cocoa.MetalFrame{Size: r.Bounds.Size(), Background: [3]float32{c.R, c.G, c.B}, Vertices: r.VertexBytes(), Batches: r.Batches}
	if r.AtlasDirty {
		frame.Atlas = r.Atlas
		frame.AtlasUpdate = r.AtlasUpdate
	}
	shown, err := gpu.Present(frame, scale)
	if shown {
		r.AtlasDirty = false
		h.Save(r)
	}
	return true, err
}
