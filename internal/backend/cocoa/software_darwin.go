//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"errors"
	"image"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// The view owns the image and the image owns the representation. AppKit
// never holds a pointer into Go storage, even between incremental draws.
type surface struct {
	rep    id
	bounds image.Rectangle
	size   point
}

func (w *Window) Present(f Frame, pixels *image.RGBA, dirty image.Rectangle) error {
	size := point{f.Width, f.Height}
	if s := w.surface; s.rep == 0 || s.bounds != pixels.Bounds() || s.size != size {
		img, rep := bitmap(pixels, size)
		if img == 0 {
			return errors.New("goicocoa: bitmap allocation failed")
		}
		msg(img, "setCacheMode:", 3) // NSImageCacheNever: the backing pixels change
		msg(w.view, "setImage:", img)
		msg(img, "release")
		w.surface = surface{rep, pixels.Bounds(), size}
	} else {
		dirty = dirty.Intersect(s.bounds)
		if dirty.Empty() {
			return nil
		}
		if !copyPixels(s.rep, pixels, dirty) {
			return errors.New("goicocoa: unavailable bitmap data")
		}
		// Invalidation is in bottom-left points, not top-left backing pixels.
		msg(w.view, "setNeedsDisplayInRect:", rect{
			float64(dirty.Min.X) / f.Scale, f.Height - float64(dirty.Max.Y)/f.Scale,
			float64(dirty.Dx()) / f.Scale, float64(dirty.Dy()) / f.Scale,
		})
	}
	msg(w.obj, "displayIfNeeded")
	return nil
}

func copyPixels(rep id, src *image.RGBA, dirty image.Rectangle) bool {
	data := objc.Send[*byte](rep, sel("bitmapData"))
	if data == nil {
		return false
	}
	stride := src.Rect.Dx() * 4
	dst := unsafe.Slice(data, stride*src.Rect.Dy())
	if dirty == src.Rect && src.Stride == stride {
		copy(dst, src.Pix)
		return true
	}
	for y := dirty.Min.Y; y < dirty.Max.Y; y++ {
		to := (y-src.Rect.Min.Y)*stride + (dirty.Min.X-src.Rect.Min.X)*4
		from := src.PixOffset(dirty.Min.X, y)
		copy(dst[to:to+dirty.Dx()*4], src.Pix[from:])
	}
	return true
}

// bitmap returns an owned image and its borrowed RGBA representation.
func bitmap(src *image.RGBA, size point) (id, id) {
	width, height := src.Rect.Dx(), src.Rect.Dy()
	rep := msg(msg(class("NSBitmapImageRep"), "alloc"), "initWithBitmapDataPlanes:pixelsWide:pixelsHigh:bitsPerSample:samplesPerPixel:hasAlpha:isPlanar:colorSpaceName:bytesPerRow:bitsPerPixel:",
		0, width, height, 8, 4, true, false, str("NSDeviceRGBColorSpace"), width*4, 32)
	if rep == 0 {
		return 0, 0
	}
	defer msg(rep, "release")
	if !copyPixels(rep, src, src.Bounds()) {
		return 0, 0
	}
	img := msg(msg(class("NSImage"), "alloc"), "initWithSize:", size)
	msg(img, "addRepresentation:", rep)
	return img, rep
}
