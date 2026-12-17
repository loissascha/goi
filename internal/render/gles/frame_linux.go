//go:build (goiwayland || goix11) && !sdl3

package gles

import (
	"image"

	"github.com/loissascha/goi/internal/render"
)

func (gpu *Device) Render(r *render.Frame, h *render.History) (image.Rectangle, error) {
	r.ResizePixels()
	dirty, err := gpu.RenderSurface(r, h)
	if err == nil && !dirty.Empty() {
		err = gpu.Read(r.Pixels, dirty)
	}
	return dirty, err
}

// RenderSurface retains the completed image on the pbuffer. No swap occurs:
// even undamaged regions remain available for expose or buffer catch-up.
func (gpu *Device) RenderSurface(r *render.Frame, h *render.History) (image.Rectangle, error) {
	dirty := h.SurfaceDamage(r)
	if dirty.Empty() {
		return dirty, nil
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
	r.AtlasDirty = false
	h.Save(r)
	return dirty, nil
}
