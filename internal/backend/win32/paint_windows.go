//go:build !sdl3 && !gogpu

package win32

import (
	"encoding/binary"
	"fmt"
	"image"
	"unsafe"

	"github.com/loissascha/goi/internal/render"
	"golang.org/x/sys/windows"
)

var (
	beginPaint   = user.NewProc("BeginPaint")
	endPaint     = user.NewProc("EndPaint")
	invalidate   = user.NewProc("InvalidateRect")
	updateWindow = user.NewProc("UpdateWindow")
	gdi          = windows.NewLazySystemDLL("gdi32.dll")
	createDIB    = gdi.NewProc("CreateDIBSection")
	deleteObject = gdi.NewProc("DeleteObject")
	stretchDIB   = gdi.NewProc("StretchDIBits")
	rectVisible  = gdi.NewProc("RectVisible")
	excludeClip  = gdi.NewProc("ExcludeClipRect")
	createIcon   = user.NewProc("CreateIconFromResourceEx")
	destroyIcon  = user.NewProc("DestroyIcon")
	sendMessage  = user.NewProc("SendMessageW")
)

type paintStruct struct {
	dc                 uintptr
	erase              int32
	rect               windows.Rect
	restore, incUpdate int32
	reserved           [32]byte
}

type bitmapHeader struct {
	size               uint32
	width, height      int32
	planes, bits       uint16
	compression, bytes uint32
	xppm, yppm         int32
	used, important    uint32
}

// Retain a top-down DIB in GDI's native byte order. Converting only damage
// here avoids GDI's expensive BI_BITFIELDS path on the basic display driver.
type surface struct {
	bitmap uintptr
	dib    []byte
	info   bitmapHeader
}

func (s *surface) release() {
	if s.bitmap != 0 {
		deleteObject.Call(s.bitmap)
		*s = surface{}
	}
}

// StretchDIBits can return zero scanlines on Windows 10 when a contiguous
// Go slice spans separate virtual allocations. Keep the staging bytes in
// one GDI allocation. The bitmap is never selected into a DC; we use its
// storage with the current tightly packed dimensions in s.info.
func (s *surface) resize(width, height int32) error {
	header := bitmapHeader{size: 40, width: width, height: -height, planes: 1, bits: 32}
	stride := int(width) * 4
	size := stride * int(height)
	if capacity := render.PixelCapacity(cap(s.dib), size); capacity != cap(s.dib) {
		alloc := header
		rows := capacity / stride
		alloc.height = -int32(rows)
		var bits *byte
		bitmap, _, err := createDIB.Call(0, uintptr(unsafe.Pointer(&alloc)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
		if bitmap == 0 {
			return fmt.Errorf("CreateDIBSection %dx%d: %w", width, rows, err)
		}
		s.release()
		s.bitmap = bitmap
		s.dib = unsafe.Slice(bits, rows*stride)
	}
	s.dib = s.dib[:size]
	s.info = header
	return nil
}

// Swap red and blue in two pixels at a time. Damage can begin on either
// pixel and may end on an odd column.
func bgra(dst, src []byte) {
	const lowBytes = 0x000000ff000000ff
	for len(src) >= 8 {
		p := binary.LittleEndian.Uint64(src)
		swap := (p ^ (p >> 16)) & lowBytes
		binary.LittleEndian.PutUint64(dst, p^swap^(swap<<16))
		src, dst = src[8:], dst[8:]
	}
	if len(src) == 4 {
		dst[0], dst[1], dst[2], dst[3] = src[2], src[1], src[0], src[3]
	}
}

func (w *Window) present(im *image.RGBA, dirty image.Rectangle) error {
	width, height := int32(im.Rect.Dx()), int32(im.Rect.Dy())
	if w.info.width != width || w.info.height != -height {
		if err := w.surface.resize(width, height); err != nil {
			return err
		}
		dirty = im.Rect
	}
	for y := dirty.Min.Y; y < dirty.Max.Y; y++ {
		i := im.PixOffset(dirty.Min.X, y)
		end := i + 4*dirty.Dx()
		offset := 4 * (y*int(width) + dirty.Min.X)
		bgra(w.dib[offset:offset+end-i], im.Pix[i:end])
	}
	if w.Video != nil {
		if err := w.Video.Overlay(w.dib, int(width), dirty); err != nil {
			return err
		}
	}
	r := windows.Rect{Left: int32(dirty.Min.X), Top: int32(dirty.Min.Y), Right: int32(dirty.Max.X), Bottom: int32(dirty.Max.Y)}
	if ok, _, e := invalidate.Call(w.hwnd, uintptr(unsafe.Pointer(&r)), 0); ok == 0 {
		return e
	}
	updateWindow.Call(w.hwnd)
	return w.err
}

func (w *Window) paint() {
	var ps paintStruct
	dc, _, e := beginPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		w.err = fmt.Errorf("BeginPaint: %w", e)
		return
	}
	defer endPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
	if len(w.dib) == 0 || ps.rect.Right <= ps.rect.Left || ps.rect.Bottom <= ps.rect.Top {
		return
	}
	x, y := uintptr(w.info.width), uintptr(-w.info.height)
	if w.Video != nil {
		r := w.Video.Clip()
		excludeClip.Call(dc, uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Max.X), uintptr(r.Max.Y))
	}
	// Windows runs a nested modal loop during an interactive resize. Scale
	// retained content there instead of recursively entering the UI callback.
	width, height := x, y
	if w.resizing {
		var r windows.Rect
		if ok, _, _ := getClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r))); ok != 0 {
			width, height = uintptr(r.Right), uintptr(r.Bottom)
		}
	}
	n, _, _ := stretchDIB.Call(dc, 0, 0, width, height, 0, 0, x, y, uintptr(unsafe.Pointer(&w.dib[0])), uintptr(unsafe.Pointer(&w.info)), 0, 0xcc0020)
	if int32(n) == -1 || n == 0 {
		// A fully clipped destination legitimately copies no scanlines.
		dest := windows.Rect{Right: int32(width), Bottom: int32(height)}
		if visible, _, _ := rectVisible.Call(dc, uintptr(unsafe.Pointer(&dest))); visible != 0 {
			w.err = fmt.Errorf("StretchDIBits %dx%d: copied %d scanlines", x, y, int32(n))
		}
	}
}

func (w *Window) installIcon() error {
	icon, err := NewIcon(w.Icon)
	if err != nil {
		return err
	}
	w.icon = icon
	sendMessage.Call(w.hwnd, 0x80, 0, icon)
	sendMessage.Call(w.hwnd, 0x80, 1, icon)
	return nil
}

// NewIcon creates an HICON owned by the caller. Release it with DestroyIcon.
func NewIcon(src image.Image) (uintptr, error) {
	b := src.Bounds()
	n := b.Dx()
	if n < 1 || n > 1024 || n != b.Dy() {
		return 0, fmt.Errorf("expected a square 1–1024 px icon")
	}
	// RT_ICON is a bottom-up BGRA bitmap followed by a DWORD-aligned AND mask.
	buf := make([]byte, 40+n*n*4+((n+31)/32)*4*n)
	*(*bitmapHeader)(unsafe.Pointer(&buf[0])) = bitmapHeader{size: 40, width: int32(n), height: int32(2 * n), planes: 1, bits: 32}
	for y := range n {
		for x := range n {
			r, g, blue, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			i := 40 + ((n-1-y)*n+x)*4
			buf[i], buf[i+1], buf[i+2], buf[i+3] = byte(blue>>8), byte(g>>8), byte(r>>8), byte(a>>8)
		}
	}
	icon, _, e := createIcon.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 1, 0x30000, uintptr(n), uintptr(n), 0)
	if icon == 0 {
		return 0, fmt.Errorf("CreateIconFromResourceEx: %w", e)
	}
	return icon, nil
}
