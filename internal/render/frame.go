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
	Clip         image.Rectangle
	First, Count int
}

// Frame owns reusable storage. Coordinates and clips are in physical pixels.
type Frame struct {
	Bounds     image.Rectangle
	Background FloatColor
	Vertices   []Vertex
	Batches    []Batch
	Atlas      *image.RGBA
	AtlasDirty bool
	Pixels     *image.RGBA
}

// VertexBytes borrows the eight packed floats per vertex until the next
// mutation of the display list. GPU uploads must copy them before returning.
func (f *Frame) VertexBytes() []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(f.Vertices))), len(f.Vertices)*int(unsafe.Sizeof(Vertex{})))
}

// The top-left pixel is opaque white for solid fills.
const AtlasSize = 1024
