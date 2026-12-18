//go:build !sdl3 && !gogpu

package win32

// POINTER_PEN_INFO contains a POINTER_INFO followed by six 32-bit fields.
// The performance counter requires 8-byte alignment even on Win32.
type pointerPenInfo struct {
	kind, id, frame, flags             uint32
	device, window                     uintptr
	x, y                               int32
	otherPoints                        [6]int32
	time, history, input, keys         uint32
	counter                            uint64
	change, padding                    uint32
	penFlags, mask, pressure, rotation uint32
	tiltX, tiltY                       int32
}
