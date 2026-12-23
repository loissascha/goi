//go:build cgo && !sdl3

package mobile

/*
#include <stdlib.h>
const char *GoiMetalOpen(const char *source);
void GoiMetalClose(void);
int GoiMetalPresent(int w, int h, float r, float g, float b,
    const void *vertices, int bytes, const unsigned *batches, int count,
    const void *atlas, int aw, int ah, int stride, int x, int y, int dx, int dy);
*/
import "C"

import (
	"context"
	"errors"
	"image"
	"unsafe"

	"github.com/loissascha/goi/internal/iosui"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/metal/shader"
)

const gpuAPI = "metal"

type metalDevice struct {
	name    string
	batches []C.uint
}

func openGPU() (graphicsDevice, error) {
	d := new(metalDevice)
	err := iosui.Do(context.Background(), func() error {
		src := C.CString(shader.Source)
		defer C.free(unsafe.Pointer(src))
		name := C.GoiMetalOpen(src)
		if name == nil {
			return errors.New("cannot create Metal device or pipeline")
		}
		d.name = C.GoString(name)
		return nil
	})
	return d, err
}

func (d *metalDevice) Name() string { return d.name }
func (d *metalDevice) Close() {
	iosui.Do(context.Background(), func() error {
		C.GoiMetalClose()
		return nil
	})
}

// Present copies all borrowed Go data before returning. The result is always
// false for bitmap damage: Metal presents directly below the selection handles.
func (d *metalDevice) Present(f *render.Frame, h *render.History, _ *image.RGBA, fresh bool) (bool, error) {
	if !fresh && h.Matches(f) {
		return false, nil
	}
	vertices := f.VertexBytes()
	d.batches = d.batches[:0]
	for _, batch := range f.Batches {
		r := batch.Clip.Intersect(f.Bounds)
		if r.Empty() {
			continue
		}
		var clear C.uint
		if batch.Clear {
			clear = 1
		}
		p := batch.Linear
		d.batches = append(d.batches, C.uint(r.Min.X), C.uint(r.Min.Y), C.uint(r.Dx()), C.uint(r.Dy()),
			C.uint(p.Min.X), C.uint(p.Min.Y), C.uint(p.Max.X), C.uint(p.Max.Y),
			C.uint(batch.First), C.uint(batch.Count), clear)
	}
	a := f.Atlas
	var pixels unsafe.Pointer
	if f.AtlasDirty {
		pixels = unsafe.Pointer(unsafe.SliceData(a.Pix))
	}
	u, c := f.AtlasUpdate.Intersect(a.Rect), f.Background
	var result C.int
	err := iosui.Do(context.Background(), func() error {
		result = C.GoiMetalPresent(C.int(f.Bounds.Dx()), C.int(f.Bounds.Dy()), C.float(c.R), C.float(c.G), C.float(c.B),
			unsafe.Pointer(unsafe.SliceData(vertices)), C.int(len(vertices)), unsafe.SliceData(d.batches), C.int(len(d.batches)/11),
			pixels, C.int(a.Rect.Dx()), C.int(a.Rect.Dy()), C.int(a.Stride), C.int(u.Min.X), C.int(u.Min.Y), C.int(u.Dx()), C.int(u.Dy()))
		if result < 0 {
			return errors.New("goiios: Metal frame submission failed")
		}
		return nil
	})
	if result > 0 {
		f.AtlasDirty = false
		h.Save(f)
	} else if err == nil {
		wake() // drawable temporarily unavailable, including in on-demand mode
	}
	return false, err
}
