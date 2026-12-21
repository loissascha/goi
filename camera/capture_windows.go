package camera

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/loissascha/goi/internal/mfvideo"
	"golang.org/x/sys/windows"
)

// Media Foundation attributes and interface IDs from mfidl.h, mfapi.h and
// mfreadwrite.h. Load lazily so Windows N can report missing media features.
var (
	mfplat           = windows.NewLazySystemDLL("mfplat.dll")
	mfStartup        = mfplat.NewProc("MFStartup")
	mfShutdown       = mfplat.NewProc("MFShutdown")
	createAttributes = mfplat.NewProc("MFCreateAttributes")
	createType       = mfplat.NewProc("MFCreateMediaType")
	enumSources      = windows.NewLazySystemDLL("mf.dll").NewProc("MFEnumDeviceSources")
	createReader     = windows.NewLazySystemDLL("mfreadwrite.dll").NewProc("MFCreateSourceReaderFromMediaSource")
	sourceType       = guid("c60ac5fe-252a-478f-a0ef-bc8fa5f7cad3")
	videoCapture     = guid("8ac3587a-4ae7-42d8-99e0-0a6013eef90f")
	symbolicLink     = guid("58f0aad8-22bf-4f8a-bb3d-d2c4978c6e2f")
	friendlyName     = guid("60d0e559-52f8-4fa2-bbce-acdb34a8ec01")
	mediaSourceIID   = guid("279a808d-aec7-40c8-9c6b-a6b492c78a66")
	callbackIID      = guid("deec8d99-fa1d-4d82-84c2-2c8969944867")
	unknownIID       = guid("00000000-0000-0000-c000-000000000046")
	asyncCallback    = guid("1e3dbeac-bb43-4c35-b507-cd644464c965")
	videoProcessing  = guid("fb394f3d-ccf1-42ee-bbb3-f9b845d5681d")
	majorType        = guid("48eba18e-f8c9-4687-bf11-0a74c9f96a8f")
	videoType        = guid("73646976-0000-0010-8000-00aa00389b71")
	subtype          = guid("f7e34c9a-42e8-4714-b74b-cb29d72c35e5")
	rgb32            = guid("00000016-0000-0010-8000-00aa00389b71")
	frameSize        = guid("1652c33d-d6b2-4012-b834-72030849a37d")
	defaultStride    = guid("644b4e48-1e02-4516-b0eb-c01ca9d49ac6")
)

const firstVideo = 0xfffffffc

func guid(s string) windows.GUID {
	id, err := windows.GUIDFromString("{" + s + "}")
	if err != nil {
		panic(err)
	}
	return id
}

func hrError(hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("camera: Media Foundation HRESULT 0x%08x", uint32(hr))
	}
	return nil
}

type comObject struct{ table *[48]uintptr }

//go:uintptrescapes
func (o *comObject) call(slot int, args ...uintptr) error {
	hr, _, _ := syscall.SyscallN(o.table[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return hrError(hr)
}

func (o *comObject) release() { o.call(2) }

func (o *comObject) text(key *windows.GUID) (string, error) {
	var p *uint16
	var n uint32
	if err := o.call(13, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&n))); err != nil {
		return "", err
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(p))
	return windows.UTF16ToString(unsafe.Slice(p, n)), nil
}

func attributes() (*comObject, error) {
	var a *comObject
	hr, _, _ := createAttributes.Call(uintptr(unsafe.Pointer(&a)), 2)
	return a, hrError(hr)
}

// Run on a dedicated MTA thread. In particular, never change the apartment of
// a window's UI thread or keep a media source open just for enumeration.
func withDevices(visit func(*comObject, Device) (bool, error)) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, proc := range []*windows.LazyProc{mfStartup, mfShutdown, createAttributes, createType, enumSources, createReader} {
		if err := proc.Find(); err != nil {
			return err
		}
	}
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil && err != syscall.Errno(1) {
		return err
	}
	defer windows.CoUninitialize()
	if hr, _, _ := mfStartup.Call(0x20070, 0); int32(hr) < 0 {
		return hrError(hr)
	}
	defer mfShutdown.Call()
	a, err := attributes()
	if err != nil {
		return err
	}
	defer a.release()
	if err = a.call(24, uintptr(unsafe.Pointer(&sourceType)), uintptr(unsafe.Pointer(&videoCapture))); err != nil {
		return err
	}
	var array **comObject
	var count uint32
	hr, _, _ := enumSources.Call(uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(&array)), uintptr(unsafe.Pointer(&count)))
	if err := hrError(hr); err != nil {
		return err
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(array))
	items := unsafe.Slice(array, count)
	defer func() {
		for _, item := range items {
			item.release()
		}
	}()
	for _, item := range items {
		id, err := item.text(&symbolicLink)
		if err != nil {
			return err
		}
		name, err := item.text(&friendlyName)
		if err != nil {
			return err
		}
		if stop, err := visit(item, Device{ID: id, Name: name}); err != nil || stop {
			return err
		}
	}
	return nil
}

func devices() ([]Device, error) {
	var list []Device
	done := make(chan error, 1)
	go func() {
		done <- withDevices(func(_ *comObject, d Device) (bool, error) { list = append(list, d); return false, nil })
	}()
	err := <-done
	return list, err
}

func open(o Options) (source, error) {
	f := newFeed()
	stop, done := make(chan struct{}), make(chan struct{})
	f.stop = func() { close(stop); <-done }
	go func() {
		defer close(done)
		found := false
		err := withDevices(func(item *comObject, d Device) (bool, error) {
			if o.DeviceID != "" && o.DeviceID != d.ID {
				return false, nil
			}
			found = true
			select {
			case <-stop:
				return true, nil
			default:
			}
			return true, captureWindows(item, o, f, stop)
		})
		if err != nil {
			f.fail(err)
		} else if !found {
			f.fail(ErrNoDevice)
		}
	}()
	return f, nil
}

func dimensions(mt *comObject) (int, int, error) {
	var size uint64
	if err := mt.call(8, uintptr(unsafe.Pointer(&frameSize)), uintptr(unsafe.Pointer(&size))); err != nil {
		return 0, 0, err
	}
	w, h := int(size>>32), int(uint32(size))
	if !validSize(w, h) {
		return 0, 0, errors.New("camera: invalid Media Foundation size")
	}
	return w, h, nil
}

func configureReader(reader *comObject, o Options, cb *readerCallback) error {
	// Select the closest native resolution before requesting decoded RGB32.
	// Avoid opening cameras to query modes during discovery.
	var best *comObject
	score := int64(1 << 62)
	for i := uintptr(0); i < 1024; i++ {
		var mt *comObject
		if reader.call(5, firstVideo, i, uintptr(unsafe.Pointer(&mt))) != nil {
			break
		}
		w, h, err := dimensions(mt)
		dx, dy := int64(w-o.Width), int64(h-o.Height)
		if d := dx*dx + dy*dy; err == nil && d < score {
			if best != nil {
				best.release()
			}
			best, score = mt, d
		} else {
			mt.release()
		}
	}
	if best != nil {
		defer best.release()
		if err := reader.call(7, firstVideo, 0, uintptr(unsafe.Pointer(best))); err != nil {
			return err
		}
	}
	var mt *comObject
	hr, _, _ := createType.Call(uintptr(unsafe.Pointer(&mt)))
	if err := hrError(hr); err != nil {
		return err
	}
	defer mt.release()
	if err := mt.call(24, uintptr(unsafe.Pointer(&majorType)), uintptr(unsafe.Pointer(&videoType))); err != nil {
		return err
	}
	if err := mt.call(24, uintptr(unsafe.Pointer(&subtype)), uintptr(unsafe.Pointer(&rgb32))); err != nil {
		return err
	}
	if err := reader.call(7, firstVideo, 0, uintptr(unsafe.Pointer(mt))); err != nil {
		return err
	}
	return updateFormat(reader, cb)
}

// The first decoded sample can signal CURRENTMEDIATYPECHANGED even
// after RGB32 negotiation. Refresh geometry before interpreting new bytes.
var errFormatChanged = errors.New("camera: Media Foundation output changed")

func updateFormat(reader *comObject, cb *readerCallback) error {
	var current *comObject
	if err := reader.call(6, firstVideo, uintptr(unsafe.Pointer(&current))); err != nil {
		return err
	}
	defer current.release()
	var format windows.GUID
	if err := current.call(10, uintptr(unsafe.Pointer(&subtype)), uintptr(unsafe.Pointer(&format))); err != nil {
		return err
	}
	if format != rgb32 {
		return errors.New("camera: Media Foundation output is no longer RGB32")
	}
	w, h, err := dimensions(current)
	if err != nil {
		return err
	}
	var stride int32
	if current.call(7, uintptr(unsafe.Pointer(&defaultStride)), uintptr(unsafe.Pointer(&stride))) != nil || stride == 0 {
		stride = int32(-4 * w)
	}
	cb.stride = int(stride)
	cb.w, cb.h, cb.offset, err = mfvideo.Visible(unsafe.Pointer(current), w, h, cb.stride)
	return err
}

func captureWindows(item *comObject, o Options, f *feed, stop <-chan struct{}) error {
	var media *comObject
	if err := item.call(33, uintptr(unsafe.Pointer(&mediaSourceIID)), uintptr(unsafe.Pointer(&media))); err != nil {
		return err
	}
	defer media.release()
	defer item.call(34) // IMFActivate::ShutdownObject
	cb := &readerCallback{table: &readerMethods, feed: f, completed: make(chan error, 1)}
	cb.pin.Pin(cb)
	liveCallbacks.Store(cb, struct{}{})
	cb.refs.Store(1)
	defer releaseCallback(cb)
	a, err := attributes()
	if err != nil {
		return err
	}
	defer a.release()
	if err = a.call(21, uintptr(unsafe.Pointer(&videoProcessing)), 1); err != nil {
		return err
	}
	if err = a.call(27, uintptr(unsafe.Pointer(&asyncCallback)), uintptr(unsafe.Pointer(cb))); err != nil {
		return err
	}
	var reader *comObject
	hr, _, _ := createReader.Call(uintptr(unsafe.Pointer(media)), uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(&reader)))
	if err := hrError(hr); err != nil {
		return err
	}
	defer reader.release()
	if err = configureReader(reader, o, cb); err != nil {
		return err
	}
	for {
		// In asynchronous mode all four output parameters must be NULL.
		if err := reader.call(9, firstVideo, 0, 0, 0, 0, 0); err != nil {
			return err
		}
		select {
		case <-stop:
			reader.call(10, firstVideo)
			return nil
		case err := <-cb.completed:
			if err == errFormatChanged {
				err = updateFormat(reader, cb)
			}
			if err != nil {
				return err
			}
		}
	}
}

// IMFSourceReaderCallback has one outstanding ReadSample at a time. COM
// owns a reference until all callbacks, including a late flush, complete.
type readerCallback struct {
	table                *[6]uintptr
	refs                 atomic.Int32
	pin                  runtime.Pinner
	feed                 *feed
	completed            chan error
	w, h, stride, offset int
}

// COM references are invisible to the Go collector. Keep the Pinner itself
// reachable until the native reader has released its last reference.
var liveCallbacks sync.Map

func releaseCallback(cb *readerCallback) uintptr {
	n := cb.refs.Add(-1)
	if n == 0 {
		cb.pin.Unpin()
		liveCallbacks.Delete(cb)
	}
	return uintptr(n)
}

var readerMethods = [6]uintptr{
	windows.NewCallback(func(cb *readerCallback, iid *windows.GUID, out **readerCallback) uintptr {
		*out = nil
		if *iid != callbackIID && *iid != unknownIID {
			return 0x80004002
		}
		cb.refs.Add(1)
		*out = cb
		return 0
	}),
	windows.NewCallback(func(cb *readerCallback) uintptr { return uintptr(cb.refs.Add(1)) }),
	windows.NewCallback(releaseCallback),
	sampleCallback(),
	windows.NewCallback(func(_ *readerCallback, _ uintptr) uintptr { return 0 }),
	windows.NewCallback(func(_ *readerCallback, _, _ uintptr) uintptr { return 0 }),
}

func sampleCallback() uintptr {
	// The LONGLONG timestamp occupies two stack words on 32-bit Windows.
	if unsafe.Sizeof(uintptr(0)) == 4 {
		return windows.NewCallback(func(cb *readerCallback, hr, _, flags, _, _ uintptr, sample *comObject) uintptr {
			return cb.receive(hr, flags, sample)
		})
	}
	return windows.NewCallback(func(cb *readerCallback, hr, _, flags, _ uintptr, sample *comObject) uintptr {
		return cb.receive(hr, flags, sample)
	})
}

func (cb *readerCallback) receive(hr, flags uintptr, sample *comObject) uintptr {
	err := hrError(hr)
	if err == nil && flags&3 != 0 {
		err = fmt.Errorf("camera: video stream stopped (0x%x)", flags)
	}
	if err == nil && flags&0x20 != 0 {
		err = errFormatChanged
	}
	if err == nil && sample != nil {
		err = cb.copySample(sample)
	}
	select {
	case cb.completed <- err:
	default:
	}
	return 0
}

func (cb *readerCallback) copySample(sample *comObject) error {
	var buf *comObject
	if err := sample.call(41, uintptr(unsafe.Pointer(&buf))); err != nil {
		return err
	}
	defer buf.release()
	var data *byte
	var n uint32
	if err := buf.call(3, uintptr(unsafe.Pointer(&data)), 0, uintptr(unsafe.Pointer(&n))); err != nil {
		return err
	}
	defer buf.call(4)
	if uint64(cb.offset) >= uint64(n) || data == nil {
		return errors.New("camera: empty RGB32 sample")
	}
	cb.feed.bgra(unsafe.Slice(data, n)[cb.offset:], cb.w, cb.h, cb.stride)
	return nil
}
