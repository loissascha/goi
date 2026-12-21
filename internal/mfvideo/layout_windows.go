// Package mfvideo interprets Media Foundation RGB32 sample layouts.
package mfvideo

import (
	"errors"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	minimum, _   = windows.GUIDFromString("{d7388766-18fe-48c6-a177-ee894867c8c4}")
	geometric, _ = windows.GUIDFromString("{66758743-7e5f-400d-980a-aa8596c85696}")
)

// MFVideoArea contains two MFOffsets followed by a SIZE.
type area struct {
	xFrac         uint16
	x             int16
	yFrac         uint16
	y             int16
	width, height int32
}

// Visible returns the offset of the lowest-addressed visible row, retaining
// the original signed stride. H.264 frames can include extra macroblock rows.
func Visible(mt unsafe.Pointer, w, h, stride int) (width, height, offset int, err error) {
	table := *(**[16]uintptr)(mt)
	for _, key := range []*windows.GUID{&minimum, &geometric} {
		var a area
		var n uint32
		hr, _, _ := syscall.SyscallN(table[15], uintptr(mt), uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&a)), unsafe.Sizeof(a), uintptr(unsafe.Pointer(&n))) // IMFAttributes::GetBlob
		if int32(hr) < 0 || uintptr(n) != unsafe.Sizeof(a) {
			continue
		}
		x, y := int(a.x), int(a.y)
		width, height = int(a.width), int(a.height)
		if x < 0 || y < 0 || width <= 0 || height <= 0 || width > w-x || height > h-y {
			return 0, 0, 0, errors.New("invalid Media Foundation display aperture")
		}
		pitch := int64(stride)
		if pitch < 0 {
			y = h - height - y
			pitch = -pitch
		}
		start := int64(y)*pitch + int64(x)*4
		if pitch < int64(w)*4 || start > 1<<31-1 {
			return 0, 0, 0, errors.New("invalid Media Foundation stride")
		}
		return width, height, int(start), nil
	}
	return w, h, 0, nil
}
