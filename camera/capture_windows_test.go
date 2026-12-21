package camera

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Use a real async Source Reader and the production camera callback without
// requiring a webcam or opening a capture device. The clip flashes white at
// the upper left and has a black patch at the lower left.
func TestWindowsReaderFile(t *testing.T) {
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires Windows Media Foundation")
	}
	path, err := filepath.Abs("../examples/video/check.mp4")
	if err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil && err != syscall.Errno(1) {
		t.Fatal(err)
	}
	defer windows.CoUninitialize()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	hr, _, _ := mfStartup.Call(0x20070, 0)
	must(hrError(hr))
	defer mfShutdown.Call()
	f := newFeed()
	cb := &readerCallback{table: &readerMethods, feed: f, completed: make(chan error, 1)}
	cb.pin.Pin(cb)
	cb.refs.Store(1)
	liveCallbacks.Store(cb, struct{}{})
	defer releaseCallback(cb)
	a, err := attributes()
	must(err)
	defer a.release()
	must(a.call(21, uintptr(unsafe.Pointer(&videoProcessing)), 1))
	must(a.call(27, uintptr(unsafe.Pointer(&asyncCallback)), uintptr(unsafe.Pointer(cb))))
	url, err := windows.UTF16PtrFromString(path)
	must(err)
	var reader *comObject
	hr, _, _ = windows.NewLazySystemDLL("mfreadwrite.dll").NewProc("MFCreateSourceReaderFromURL").Call(uintptr(unsafe.Pointer(url)), uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(&reader)))
	must(hrError(hr))
	defer reader.release()
	must(configureReader(reader, Options{Width: 640, Height: 360}, cb))
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	for i := 0; i < 12; {
		must(reader.call(9, firstVideo, 0, 0, 0, 0, 0))
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case err := <-cb.completed:
			if err == errFormatChanged {
				must(updateFormat(reader, cb))
				continue
			}
			must(err)
		}
		frame, err := f.read(ctx, nil, nil)
		must(err)
		if frame.Rect.Dx() != 640 || frame.Rect.Dy() != 360 {
			t.Fatal(frame.Rect)
		}
		pixel := frame.NRGBAAt(30, 30)
		if i == 0 && min(pixel.R, pixel.G, pixel.B) < 220 || i == 11 && max(pixel.R, pixel.G, pixel.B) > 40 {
			t.Fatal(i, pixel)
		}
		i++
	}
	must(reader.call(10, firstVideo))
}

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
