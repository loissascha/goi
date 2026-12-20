package camera

import (
	"image/color"
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Exercise the COM callback ABI with a synthetic IMFSample, without activating
// a device or depending on any installed Media Foundation codec.
func TestReaderCallback(t *testing.T) {
	f := newFeed()
	cb := &readerCallback{table: &readerMethods, feed: f, completed: make(chan error, 1), w: 1, h: 1, stride: 4}
	cb.refs.Store(1)
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(cb)
	var ref *readerCallback
	hr, _, _ := syscall.SyscallN(cb.table[0], uintptr(unsafe.Pointer(cb)), uintptr(unsafe.Pointer(&callbackIID)), uintptr(unsafe.Pointer(&ref)))
	if hr != 0 || ref != cb || cb.refs.Load() != 2 {
		t.Fatal(hr, ref)
	}
	syscall.SyscallN(cb.table[2], uintptr(unsafe.Pointer(cb)))
	if cb.refs.Load() != 1 {
		t.Fatal("unbalanced Release")
	}
	data := []byte{3, 2, 1, 0}
	pin.Pin(&data[0])
	buf := &comObject{table: new([48]uintptr)}
	pin.Pin(buf)
	buf.table[3] = windows.NewCallback(func(_ *comObject, p **byte, _ *uint32, n *uint32) uintptr {
		*p = &data[0]
		*n = 4
		return 0
	})
	buf.table[4] = windows.NewCallback(func(_ *comObject) uintptr { return 0 })
	buf.table[2] = buf.table[4]
	sample := &comObject{table: new([48]uintptr)}
	pin.Pin(sample)
	sample.table[41] = windows.NewCallback(func(_ *comObject, out **comObject) uintptr { *out = buf; return 0 })
	if unsafe.Sizeof(uintptr(0)) == 4 {
		syscall.SyscallN(cb.table[3], uintptr(unsafe.Pointer(cb)), 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(sample)))
	} else {
		syscall.SyscallN(cb.table[3], uintptr(unsafe.Pointer(cb)), 0, 0, 0, 0, uintptr(unsafe.Pointer(sample)))
	}
	if err := <-cb.completed; err != nil {
		t.Fatal(err)
	}
	frame, err := f.read(t.Context(), nil, nil)
	if err != nil || frame.NRGBAAt(0, 0) != (color.NRGBA{1, 2, 3, 255}) {
		t.Fatal(frame, err)
	}
}
