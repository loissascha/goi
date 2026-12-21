//go:build !gogpu && !sdl3

package d3d11

import (
	"fmt"
	"image"
	"unsafe"

	"github.com/loissascha/goi/internal/render"
	"golang.org/x/sys/windows"
)

func (d *Device) resize(size image.Point) error {
	if size == d.size {
		return nil
	}
	d.ctx.call(33, 0, 0, 0) // release the context's back-buffer reference
	d.rtv.release()
	d.rtv = nil
	if err := check("ResizeBuffers", d.swap.call(13, 0, uintptr(size.X), uintptr(size.Y), 0, 0)); err != nil {
		return err
	}
	var back *object
	if err := check("GetBuffer", d.swap.call(9, 0, uintptr(unsafe.Pointer(&textureIID)), uintptr(unsafe.Pointer(&back)))); err != nil {
		return err
	}
	defer back.release()
	if err := check("render target", d.dev.call(9, uintptr(unsafe.Pointer(back)), 0, uintptr(unsafe.Pointer(&d.rtv)))); err != nil {
		return err
	}
	viewport := [6]float32{0, 0, float32(size.X), float32(size.Y), 0, 1}
	d.ctx.call(44, 1, uintptr(unsafe.Pointer(&viewport)))
	d.size = size
	return nil
}

func (d *Device) upload(f *render.Frame) error {
	size := f.Atlas.Rect.Size()
	region := f.AtlasUpdate
	if size != d.atlasSize {
		d.srv.release()
		d.atlas.release()
		d.srv, d.atlas = nil, nil
		desc := [11]uint32{uint32(size.X), uint32(size.Y), 1, 1, 28, 1, 0, 0, 8, 0, 0} // RGBA8 shader resource
		if err := check("atlas", d.dev.call(5, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&d.atlas)))); err != nil {
			return err
		}
		if err := check("atlas view", d.dev.call(7, uintptr(unsafe.Pointer(d.atlas)), 0, uintptr(unsafe.Pointer(&d.srv)))); err != nil {
			return err
		}
		d.ctx.call(8, 0, 1, uintptr(unsafe.Pointer(&d.srv)))
		d.atlasSize = size
		region = f.Atlas.Rect
	} else if !f.AtlasDirty {
		return nil
	}
	if region.Empty() {
		region = f.Atlas.Rect
	}
	box := [6]uint32{uint32(region.Min.X), uint32(region.Min.Y), 0, uint32(region.Max.X), uint32(region.Max.Y), 1}
	offset := f.Atlas.PixOffset(region.Min.X, region.Min.Y)
	d.ctx.call(48, uintptr(unsafe.Pointer(d.atlas)), 0, uintptr(unsafe.Pointer(&box)), uintptr(unsafe.Pointer(&f.Atlas.Pix[offset])), uintptr(f.Atlas.Stride), 0)
	return nil
}

func (d *Device) draw(f *render.Frame) error {
	if err := d.resize(f.Bounds.Size()); err != nil {
		return err
	}
	// Flip-model Present unbinds the previous target.
	d.ctx.call(33, 1, uintptr(unsafe.Pointer(&d.rtv)), 0)
	c := f.Background
	clear := [4]float32{c.R, c.G, c.B, 1}
	d.ctx.call(50, uintptr(unsafe.Pointer(d.rtv)), uintptr(unsafe.Pointer(&clear)))
	if f.Atlas != nil {
		if err := d.upload(f); err != nil {
			return err
		}
	}
	data := f.VertexBytes()
	if len(data) == 0 {
		return nil
	}
	if len(data) > 1<<30 {
		return fmt.Errorf("d3d11: display list too large")
	}
	if len(data) > d.capacity {
		d.vertices.release()
		d.vertices = nil
		d.capacity = max(4096, len(data)+len(data)/4)
		desc := [6]uint32{uint32(d.capacity), 0, 1}
		if err := check("vertex buffer", d.dev.call(3, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&d.vertices)))); err != nil {
			return err
		}
		stride, offset := uint32(32), uint32(0)
		d.ctx.call(18, 0, 1, uintptr(unsafe.Pointer(&d.vertices)), uintptr(unsafe.Pointer(&stride)), uintptr(unsafe.Pointer(&offset)))
	}
	box := [6]uint32{0, 0, 0, uint32(len(data)), 1, 1}
	d.ctx.call(48, uintptr(unsafe.Pointer(d.vertices)), 0, uintptr(unsafe.Pointer(&box)), uintptr(unsafe.Pointer(&data[0])), 0, 0)
	var prev image.Rectangle
	var replace bool
	for i, b := range f.Batches {
		if i == 0 || b.Linear != prev {
			prev = b.Linear
			state := struct {
				sizes  [4]float32
				bounds [4]int32
			}{
				[4]float32{float32(d.size.X), float32(d.size.Y), float32(d.atlasSize.X), float32(d.atlasSize.Y)},
				[4]int32{int32(prev.Min.X), int32(prev.Min.Y), int32(prev.Max.X), int32(prev.Max.Y)},
			}
			d.ctx.call(48, uintptr(unsafe.Pointer(d.constants)), 0, 0, uintptr(unsafe.Pointer(&state)), 0, 0)
		}
		if i == 0 || replace != b.Clear {
			replace = b.Clear
			blend := d.blend
			if replace {
				blend = nil
			}
			d.ctx.call(35, uintptr(unsafe.Pointer(blend)), 0, 0xffffffff)
		}
		r := b.Clip.Intersect(f.Bounds)
		if r.Empty() {
			continue
		}
		scissor := windows.Rect{Left: int32(r.Min.X), Top: int32(r.Min.Y), Right: int32(r.Max.X), Bottom: int32(r.Max.Y)}
		d.ctx.call(45, 1, uintptr(unsafe.Pointer(&scissor)))
		d.ctx.call(13, uintptr(b.Count), uintptr(b.First))
	}
	return nil
}

func (d *Device) Present(f *render.Frame, h *render.History) (bool, error) {
	if h.Matches(f) {
		return false, nil
	}
	if err := d.draw(f); err != nil {
		return false, err
	}
	if err := check("Present", d.swap.call(8, 1, 0)); err != nil {
		return false, err
	}
	f.AtlasDirty = false
	h.Save(f)
	return true, nil
}
