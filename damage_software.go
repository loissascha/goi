//go:build !sdl3 && ((linux && goiwayland) || (darwin && goicocoa))

package goi

import (
	"image"
	"math"
)

// Keep the last display list, not a second copy of the framebuffer. The
// glyph atlas is append-only until reset, so existing UVs remain valid.
type frameHistory struct {
	bounds     image.Rectangle
	background FloatColor
	atlas      *image.RGBA
	vertices   []Vertex
	batches    []batch
}

func (h *frameHistory) render(r *Renderer) image.Rectangle {
	region := h.damage(r)
	r.rasterizeRegion(region)
	h.save(r)
	return region
}

func (h *frameHistory) save(r *Renderer) {
	h.bounds, h.background, h.atlas = r.bounds, r.background, r.atlas.img
	h.vertices, r.vertices = r.vertices, h.vertices[:0]
	h.batches, r.batches = r.batches, h.batches[:0]
}

func (h *frameHistory) damage(r *Renderer) image.Rectangle {
	if h.bounds != r.bounds || h.background != r.background || h.atlas != r.atlas.img || r.pixels == nil {
		return r.bounds
	}
	var dirty image.Rectangle
	// Match batches in paint order. For an insertion or removal, include
	// both the previous coverage and the new one; replay all intersecting
	// layers over the background so translucent draws never accumulate.
	for i := 0; i < max(len(h.batches), len(r.batches)); i++ {
		var before, after batch
		if i < len(h.batches) {
			before = h.batches[i]
		}
		if i < len(r.batches) {
			after = r.batches[i]
		}
		old := h.vertices[before.first : before.first+before.count]
		cur := r.vertices[after.first : after.first+after.count]
		if before.clip == after.clip {
			for len(old) > 0 && len(cur) > 0 && [3]Vertex(old) == [3]Vertex(cur) {
				old, cur = old[3:], cur[3:]
			}
			for len(old) > 0 && len(cur) > 0 && [3]Vertex(old[len(old)-3:]) == [3]Vertex(cur[len(cur)-3:]) {
				old, cur = old[:len(old)-3], cur[:len(cur)-3]
			}
		}
		dirty = dirty.Union(coverage(old, before.clip)).Union(coverage(cur, after.clip))
		if dirty == r.bounds {
			break
		}
	}
	return dirty
}

func coverage(vertices []Vertex, clip image.Rectangle) image.Rectangle {
	if len(vertices) == 0 {
		return image.Rectangle{}
	}
	lo, hi := vertices[0].Position, vertices[0].Position
	for _, v := range vertices[1:] {
		p := v.Position
		lo.X, lo.Y = min(lo.X, p.X), min(lo.Y, p.Y)
		hi.X, hi.Y = max(hi.X, p.X), max(hi.Y, p.Y)
	}
	return image.Rect(int(math.Floor(float64(lo.X))), int(math.Floor(float64(lo.Y))),
		int(math.Ceil(float64(hi.X))), int(math.Ceil(float64(hi.Y)))).Intersect(clip)
}
