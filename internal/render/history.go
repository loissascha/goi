//go:build !sdl3

package render

import (
	"image"
	"math"
	"slices"
)

// Keep the last display list, not a second copy of the framebuffer. The
// glyph region is append-only until reset. Image slots can be reused with
// identical UVs, so replacing their pixels also invalidates the history.
type History struct {
	video        VideoFrame
	bounds       image.Rectangle
	background   FloatColor
	atlas        *image.RGBA
	imageVersion uint64
	vertices     []Vertex
	batches      []Batch
}

func (h *History) Matches(r *Frame) bool {
	return h.video == r.Video && !r.AtlasDirty && h.imageVersion == r.ImageVersion && h.bounds == r.Bounds && h.background == r.Background && h.atlas == r.Atlas &&
		slices.Equal(h.batches, r.Batches) && slices.Equal(h.vertices, r.Vertices)
}

func (h *History) Save(r *Frame) {
	h.video = r.Video
	h.bounds, h.background, h.atlas = r.Bounds, r.Background, r.Atlas
	h.imageVersion = r.ImageVersion
	h.vertices, r.Vertices = r.Vertices, h.vertices[:0]
	h.batches, r.Batches = r.Batches, h.batches[:0]
}

func (h *History) Damage(r *Frame) image.Rectangle {
	if r.Pixels == nil {
		return r.Bounds
	}
	return h.SurfaceDamage(r)
}

// SurfaceDamage compares display lists when the previous image is retained
// outside the Go framebuffer, e.g. in an EGL pbuffer.
func (h *History) SurfaceDamage(r *Frame) image.Rectangle {
	if h.bounds != r.Bounds || h.background != r.Background || h.atlas != r.Atlas {
		return r.Bounds
	}
	var dirty image.Rectangle
	// Match batches in paint order. For an insertion or removal, include
	// both the previous coverage and the new one; replay all intersecting
	// layers over the background so translucent draws never accumulate.
	for i := 0; i < max(len(h.batches), len(r.Batches)); i++ {
		var before, after Batch
		if i < len(h.batches) {
			before = h.batches[i]
		}
		if i < len(r.Batches) {
			after = r.Batches[i]
		}
		if after.Clear && h.video != r.Video {
			dirty = dirty.Union(after.Clip)
		}
		old := h.vertices[before.First : before.First+before.Count]
		cur := r.Vertices[after.First : after.First+after.Count]
		// Replaced image pixels can leave vertices unchanged. Images occupy
		// atlas rows starting at AtlasSize (normalized Y >= 1). Removed or
		// moved triangles are already covered by the list comparison below.
		if h.imageVersion != r.ImageVersion {
			for j := 0; j < len(cur); j += 3 {
				v := cur[j : j+3]
				if v[0].TexCoord.Y >= 1 || v[1].TexCoord.Y >= 1 || v[2].TexCoord.Y >= 1 {
					dirty = dirty.Union(coverage(v, after.Clip))
				}
			}
		}
		if before.Clear == after.Clear && before.Clip == after.Clip && before.Linear == after.Linear {
			for len(old) > 0 && len(cur) > 0 && [3]Vertex(old) == [3]Vertex(cur) {
				old, cur = old[3:], cur[3:]
			}
			for len(old) > 0 && len(cur) > 0 && [3]Vertex(old[len(old)-3:]) == [3]Vertex(cur[len(cur)-3:]) {
				old, cur = old[:len(old)-3], cur[:len(cur)-3]
			}
		}
		dirty = dirty.Union(coverage(old, before.Clip)).Union(coverage(cur, after.Clip))
		if dirty == r.Bounds {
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
