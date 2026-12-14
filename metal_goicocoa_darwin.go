//go:build goicocoa && !sdl3

package goi

import (
	"slices"
	"unsafe"

	"github.com/loissascha/goi/internal/cocoa"
)

func (r *Renderer) renderMetal(scale float64) (bool, error) {
	h := &r.history
	// Each drawable is independent. Repaint all batches when something
	// changed; avoid obtaining a drawable at all for an identical frame.
	if !r.atlas.dirty && h.bounds == r.bounds && h.background == r.background && h.atlas == r.atlas.img &&
		slices.Equal(h.batches, r.batches) && slices.Equal(h.vertices, r.vertices) {
		return false, nil
	}
	r.commands = r.commands[:0]
	for _, b := range r.batches {
		r.commands = append(r.commands, cocoa.MetalBatch{Clip: b.clip, First: b.first, Count: b.count})
	}
	// goi.metal consumes eight packed floats per vertex. Present copies
	// the bytes into a GPU-owned buffer before this slice is reused.
	vertices := unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(r.vertices))), len(r.vertices)*int(unsafe.Sizeof(Vertex{})))
	c := r.background
	frame := cocoa.MetalFrame{Size: r.bounds.Size(), Background: [3]float32{c.R, c.G, c.B}, Vertices: vertices, Batches: r.commands}
	if r.atlas.dirty {
		frame.Atlas = r.atlas.img
	}
	shown, err := r.gpu.Present(frame, scale)
	if shown {
		r.atlas.dirty = false
		h.save(r)
	}
	return true, err
}
