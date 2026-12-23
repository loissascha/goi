//go:build !android && (amd64 || arm64)

package icons

import (
	"image"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/loissascha/goi"
)

// Some installed sets use SVG filters, masks and CSS outside the portable
// decoder's subset. Resolve librsvg lazily, without a build-time dependency.
type svgLibrary struct {
	parse          func(*byte, uintptr, uintptr) uintptr
	render         func(uintptr, uintptr, *[4]float64, uintptr) int32
	unref          func(uintptr)
	surface        func(int32, int32, int32) uintptr
	destroySurface func(uintptr)
	context        func(uintptr) uintptr
	destroy        func(uintptr)
	flush          func(uintptr)
	data           func(uintptr) *byte
}

var loadSVG = sync.OnceValue(func() *svgLibrary {
	h, err := purego.Dlopen("librsvg-2.so.2", purego.RTLD_LOCAL|purego.RTLD_NOW)
	if err != nil {
		return nil
	}
	lib := new(svgLibrary)
	for name, f := range map[string]any{
		"rsvg_handle_new_from_data": &lib.parse, "rsvg_handle_render_document": &lib.render, "g_object_unref": &lib.unref,
		"cairo_image_surface_create": &lib.surface, "cairo_surface_destroy": &lib.destroySurface,
		"cairo_create": &lib.context, "cairo_destroy": &lib.destroy, "cairo_surface_flush": &lib.flush,
		"cairo_image_surface_get_data": &lib.data,
	} {
		p, err := purego.Dlsym(h, name)
		if err != nil {
			purego.Dlclose(h)
			return nil
		}
		purego.RegisterFunc(f, p)
	}
	return lib
})

func init() { complexSVG = renderSVG }
func renderSVG(data []byte, size int) *goi.Icon {
	lib := loadSVG()
	if lib == nil {
		return nil
	}
	handle := lib.parse(&data[0], uintptr(len(data)), 0)
	if handle == 0 {
		return nil
	}
	defer lib.unref(handle)
	surface := lib.surface(0, int32(size), int32(size)) // CAIRO_FORMAT_ARGB32
	defer lib.destroySurface(surface)
	cr := lib.context(surface)
	defer lib.destroy(cr)
	rect := [4]float64{0, 0, float64(size), float64(size)}
	if lib.render(handle, cr, &rect, 0) == 0 {
		return nil
	}
	lib.flush(surface)
	p := lib.data(surface)
	if p == nil {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	buf := unsafe.Slice(p, len(img.Pix))
	for i := 0; i < len(buf); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = buf[i+2], buf[i+1], buf[i], buf[i+3]
	}
	icon, _ := goi.NewImageIcon(img)
	return icon
}
