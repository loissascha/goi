//go:build (goiwayland || goix11) && !sdl3

package gles

import (
	"image"

	"github.com/loissascha/goi/internal/render"
)

func (gpu *Device) Render(r *render.Frame, h *render.History) (image.Rectangle, error) {
	dirty := h.Damage(r)
	if dirty.Empty() {
		return dirty, nil
	}
	if r.Pixels == nil || r.Pixels.Bounds() != r.Bounds {
		r.Pixels = image.NewRGBA(r.Bounds)
	}
	var atlas *image.RGBA
	if r.AtlasDirty {
		atlas = r.Atlas
	}
	c := r.Background
	if err := gpu.Begin(r.Bounds, dirty, c.R, c.G, c.B, r.VertexBytes(), atlas); err != nil {
		return dirty, err
	}
	for _, b := range r.Batches {
		if clip := b.Clip.Intersect(dirty); !clip.Empty() {
			gpu.Draw(clip, b.First, b.Count)
		}
	}
	if err := gpu.Read(r.Pixels, dirty); err != nil {
		return dirty, err
	}
	r.AtlasDirty = false
	h.Save(r)
	return dirty, nil
}
