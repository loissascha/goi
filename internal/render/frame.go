//go:build !sdl3

// Package render defines the display list shared by the native renderers.
package render

import (
	"image"
	"unsafe"
)

type Point struct{ X, Y float32 }
type FloatColor struct{ R, G, B, A float32 }
type Vertex struct {
	Position Point
	Color    FloatColor
	TexCoord Point
}

type Batch struct {
	Clear        bool // replace the clip with transparent black for native video
	Clip         image.Rectangle
	Linear       image.Rectangle // bilinear sampling bounds in atlas pixels; empty selects nearest
	First, Count int
}

// Frame owns reusable storage. Coordinates and clips are in physical pixels.
type Frame struct {
	Video        VideoFrame
	LinearImages bool // active renderer supports per-batch bilinear filtering
	Bounds       image.Rectangle
	Background   FloatColor
	Vertices     []Vertex
	Batches      []Batch
	Atlas        *image.RGBA
	AtlasDirty   bool
	AtlasUpdate  image.Rectangle // union since last upload; empty on full replacement
	ImageVersion uint64
	gpuVertices  []Vertex
	Pixels       *image.RGBA

	// WebGL opts into stable atlas slots and a bounded list of smaller
	// uploads to reduce copies between WASM, JavaScript and the GPU.
	AtlasRegions []image.Rectangle
	// WebGL reports the hardware limit before packing the first frame.
	MaxTexture int
}

// VideoFrame is separate from the atlas. Box is the full fitted picture,
// even when only part of it intersects the Clear batch.
type VideoFrame struct {
	Pixels   *image.RGBA
	Box      image.Rectangle
	Sequence uint64
}

// PixelCapacity keeps nearby resize steps in the same allocation. Allocate
// exactly on first use, allow bounded headroom on growth, and give memory
// back when a window shrinks to less than half its previous storage.
func PixelCapacity(current, size int) int {
	if size <= current && size >= current/2 {
		return current
	}
	if current > 0 && size > current && size < 256<<20 {
		return size + min(size/8, 2<<20, (256<<20)-size)
	}
	return size
}

// ResizePixels invalidates the whole image on a size change. Callers must
// repaint it before presentation, including when the byte slice was reused.
func (f *Frame) ResizePixels() bool {
	if f.Pixels != nil && f.Pixels.Rect == f.Bounds {
		return false
	}
	if f.Pixels == nil {
		f.Pixels = image.NewRGBA(f.Bounds)
		return true
	}
	w, h := f.Bounds.Dx(), f.Bounds.Dy()
	if w <= 0 || h <= 0 || w > int(^uint(0)>>1)/4/h {
		f.Pixels = image.NewRGBA(f.Bounds)
		return true
	}
	p := f.Pixels
	size := 4 * w * h
	if capacity := PixelCapacity(cap(p.Pix), size); capacity != cap(p.Pix) {
		p.Pix = make([]byte, size, capacity)
	} else {
		p.Pix = p.Pix[:size]
	}
	p.Rect, p.Stride = f.Bounds, 4*w
	return true
}

// VertexBytes borrows the eight packed floats per vertex until the next
// mutation of the display list. GPU uploads must copy them before returning.
func (f *Frame) VertexBytes() []byte {
	v := f.Vertices
	// Keep display-list coordinates stable for damage tracking even when
	// adding images grows the texture beyond the fixed glyph region.
	if f.Atlas != nil && (f.Atlas.Rect.Dx() != AtlasSize || f.Atlas.Rect.Dy() != AtlasSize) {
		f.gpuVertices = append(f.gpuVertices[:0], v...)
		v = f.gpuVertices
		sx, sy := AtlasSize/float32(f.Atlas.Rect.Dx()), AtlasSize/float32(f.Atlas.Rect.Dy())
		for i := range v {
			v[i].TexCoord.X *= sx
			v[i].TexCoord.Y *= sy
		}
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(v))), len(v)*int(unsafe.Sizeof(Vertex{})))
}

// The top-left pixel is opaque white for solid fills.
const AtlasSize = 1024
