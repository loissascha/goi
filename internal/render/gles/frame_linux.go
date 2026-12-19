//go:build !android && !sdl3 && !gogpu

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
		if sub := r.AtlasUpdate; !sub.Empty() {
			gpu.uploadRegion(atlas, sub)
			atlas = nil
		}
	}
	c := r.Background
	if err := gpu.Begin(r.Bounds, dirty, c.R, c.G, c.B, r.VertexBytes(), atlas); err != nil {
		return dirty, err
	}
	var linear image.Rectangle
	setFilter := func(rect image.Rectangle) {
		gpu.gl.uniform4i(gpu.filterLocation, int32(rect.Min.X), int32(rect.Min.Y), int32(rect.Max.X), int32(rect.Max.Y))
		linear = rect
	}
	for _, b := range r.Batches {
		if clip := b.Clip.Intersect(dirty); !clip.Empty() {
			if linear != b.Linear {
				setFilter(b.Linear)
			}
			gpu.Draw(clip, b.First, b.Count)
		}
	}
	if !linear.Empty() {
		setFilter(image.Rectangle{})
	}
	r.AtlasDirty = false
	h.Save(r)
	return dirty, nil
}

func (gpu *Device) uploadRegion(atlas *image.RGBA, sub image.Rectangle) {
	g := &gpu.gl
	g.pixelStorei(0x0cf2, int32(atlas.Stride/4)) // GL_UNPACK_ROW_LENGTH
	g.texSubImage2D(texture2D, 0, int32(sub.Min.X), int32(sub.Min.Y), int32(sub.Dx()), int32(sub.Dy()), rgba, unsignedByte, &atlas.Pix[atlas.PixOffset(sub.Min.X, sub.Min.Y)])
	g.pixelStorei(0x0cf2, 0)
}
