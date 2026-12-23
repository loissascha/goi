//go:build !sdl3 && (!android || cgo)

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
	if gpu.videoTexture != 0 && r.Video.Pixels == nil {
		gpu.gl.deleteTextures(1, &gpu.videoTexture)
		gpu.videoTexture, gpu.videoSize = 0, image.Point{}
	}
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
			if b.Clear {
				if r.Video.Pixels != nil {
					gpu.video(r.Video, clip, b)
				} else {
					// The native video layer is behind the Android bitmap.
					gpu.clip(clip)
					gpu.gl.clearColor(0, 0, 0, 0)
					gpu.gl.clear(0x4000)
				}
				continue
			}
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

func (d *Device) video(v render.VideoFrame, clip image.Rectangle, batch render.Batch) {
	g := &d.gl
	if d.videoTexture == 0 {
		g.genTextures(1, &d.videoTexture)
		g.bindTexture(texture2D, d.videoTexture)
		g.texParameteri(texture2D, 0x2801, 0x2601) // linear
		g.texParameteri(texture2D, 0x2800, 0x2601)
		g.texParameteri(texture2D, 0x2802, 0x812f) // clamp to edge
		g.texParameteri(texture2D, 0x2803, 0x812f)
	} else {
		g.bindTexture(texture2D, d.videoTexture)
	}
	p, b := v.Pixels, v.Box
	if d.videoSize != p.Rect.Size() {
		g.texImage2D(texture2D, 0, rgba, int32(p.Rect.Dx()), int32(p.Rect.Dy()), 0, rgba, unsignedByte, &p.Pix[0])
		d.videoSize = p.Rect.Size()
	} else {
		g.texSubImage2D(texture2D, 0, 0, 0, int32(p.Rect.Dx()), int32(p.Rect.Dy()), rgba, unsignedByte, &p.Pix[0])
	}
	g.uniform4i(d.videoLocation, int32(b.Min.X), int32(b.Min.Y), int32(b.Dx()), int32(b.Dy()))
	d.Draw(clip, batch.First, batch.Count)
	g.uniform4i(d.videoLocation, 0, 0, 0, 0)
	g.bindTexture(texture2D, d.texture)
}

func (gpu *Device) uploadRegion(atlas *image.RGBA, sub image.Rectangle) {
	g := &gpu.gl
	g.pixelStorei(0x0cf2, int32(atlas.Stride/4)) // GL_UNPACK_ROW_LENGTH
	g.texSubImage2D(texture2D, 0, int32(sub.Min.X), int32(sub.Min.Y), int32(sub.Dx()), int32(sub.Dy()), rgba, unsignedByte, &atlas.Pix[atlas.PixOffset(sub.Min.X, sub.Min.Y)])
	g.pixelStorei(0x0cf2, 0)
}
