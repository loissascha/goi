package goi

import (
	"image"
	"image/color"
)

// DynamicImage wraps a fixed-size pixel buffer for repeated use with Image,
// DrawImage and ImageTexture. Modify the source and mark changes before its
// first use in a frame. Do not write during drawing or from another goroutine.
// The cache owns the rendering resources; the caller owns the source.
type DynamicImage struct {
	src     image.Image
	dirty   image.Rectangle
	version uint64
}

// NewDynamicImage borrows src without copying. *image.NRGBA avoids conversion.
func NewDynamicImage(src image.Image) *DynamicImage {
	return &DynamicImage{src: src}
}

func (d *DynamicImage) Bounds() image.Rectangle { return d.src.Bounds() }
func (d *DynamicImage) ColorModel() color.Model { return d.src.ColorModel() }
func (d *DynamicImage) At(x, y int) color.Color { return d.src.At(x, y) }

// MarkDirty schedules a full update on next use.
func (d *DynamicImage) MarkDirty() { d.MarkDirtyRect(d.Bounds()) }

// MarkDirtyRect unions changes in source coordinates. Renderers may upload
// a larger region, for example after a change of atlas placement.
func (d *DynamicImage) MarkDirtyRect(r image.Rectangle) {
	if r = r.Intersect(d.Bounds()); !r.Empty() {
		d.dirty = d.dirty.Union(r)
		d.version++
	}
}
