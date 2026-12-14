//go:build goiwayland && !sdl3

package goi

import (
	"image"
	"unsafe"
)

func (r *Renderer) renderGLES() (image.Rectangle, error) {
	dirty := r.history.damage(r)
	if dirty.Empty() {
		return dirty, nil
	}
	if r.pixels == nil || r.pixels.Bounds() != r.bounds {
		r.pixels = image.NewRGBA(r.bounds)
	}
	var atlas *image.RGBA
	if r.atlas.dirty {
		atlas = r.atlas.img
	}
	// Vertex contains only eight float32 values. Begin copies the bytes
	// into a GL buffer before the display lists are exchanged.
	data := unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(r.vertices))), len(r.vertices)*int(unsafe.Sizeof(Vertex{})))
	c := r.background
	if err := r.gpu.Begin(r.bounds, dirty, c.R, c.G, c.B, data, atlas); err != nil {
		return dirty, err
	}
	for _, b := range r.batches {
		if clip := b.clip.Intersect(dirty); !clip.Empty() {
			r.gpu.Draw(clip, b.first, b.count)
		}
	}
	if err := r.gpu.Read(r.pixels, dirty); err != nil {
		return dirty, err
	}
	r.atlas.dirty = false
	r.history.save(r)
	return dirty, nil
}
