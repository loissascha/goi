//go:build amd64 && !gogpu && !sdl3

package video

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/backend/win32"
	"golang.org/x/sys/windows"
)

// SystemMediaTransportControls is optional. Its WinRT factory uses the
// top-level application window, never the child used for playback.
var (
	combase       = windows.NewLazySystemDLL("combase.dll")
	roInit        = combase.NewProc("RoInitialize")
	roDone        = combase.NewProc("RoUninitialize")
	roFactory     = combase.NewProc("RoGetActivationFactory")
	roActivate    = combase.NewProc("RoActivateInstance")
	createHString = combase.NewProc("WindowsCreateString")
	deleteHString = combase.NewProc("WindowsDeleteString")
	buttonIID     = guid("0557e996-7b23-5bae-aa81-ea0d671143a4")
	positionIID   = guid("44e34f15-bdc0-50a7-ace4-39e91fb753f1")
	unknownIID    = guid("00000000-0000-0000-c000-000000000046")
	agileIID      = guid("94ea2b94-e9cc-49e0-c0ff-ee64ca8f5b90")
)

type transportSession struct {
	hwnd                         uintptr
	requests                     chan mediaRequest
	attempted, initialized       bool
	controls, extended, timeline *object
	button, position             subscription
	status                       uintptr
	last                         time.Duration
	speed                        float32
	err                          error
}

type mediaRequest struct{ action, ms int }

const stopMedia = mediaSkip + 1

func (s *transportSession) init(hwnd uintptr) {
	s.hwnd = hwnd
	s.requests = make(chan mediaRequest, 64)
}

// Never run player code inside a WinRT callback or a nested window
// procedure. The queue belongs to this layer, so stale events cannot
// control a replacement source or a reused HWND.
func enqueue(q chan mediaRequest, action, ms int) bool {
	select {
	case q <- mediaRequest{action, ms}:
		return true
	default:
		return false
	}
}

func (s *transportSession) AppCommand(command uint16) bool {
	switch command {
	case 13:
		return enqueue(s.requests, stopMedia, 0)
	case 14:
		return enqueue(s.requests, mediaToggle, 0)
	case 46:
		return enqueue(s.requests, mediaPlay, 0)
	case 47:
		return enqueue(s.requests, mediaPause, 0)
	case 49:
		return enqueue(s.requests, mediaSkip, 10000)
	case 50:
		return enqueue(s.requests, mediaSkip, -10000)
	}
	return false
}

func (l *layer) DispatchMedia() bool {
	n := len(l.requests)
	for range n {
		r := <-l.requests
		if r.action == stopMedia {
			l.player.Pause()
			l.player.Seek(0)
		} else {
			l.player.transport(r.action, r.ms)
		}
	}
	return n > 0
}

// ITypedEventHandler delegates are agile IUnknown objects. COM may keep
// a reference after unsubscription while an invocation is in flight.
type delegate struct {
	table *[4]uintptr
	iid   windows.GUID
	refs  atomic.Int32
	pin   runtime.Pinner
	hwnd  uintptr
	q     chan mediaRequest
}

var delegates sync.Map

func releaseDelegate(d *delegate) uintptr {
	n := d.refs.Add(-1)
	if n == 0 {
		d.pin.Unpin()
		delegates.Delete(d)
	}
	return uintptr(n)
}

var delegateTable = [4]uintptr{
	windows.NewCallback(func(d *delegate, iid *windows.GUID, out **delegate) uintptr {
		if *iid != d.iid && *iid != unknownIID && *iid != agileIID {
			*out = nil
			return 0x80004002
		}
		d.refs.Add(1)
		*out = d
		return 0
	}),
	windows.NewCallback(func(d *delegate) uintptr { return uintptr(d.refs.Add(1)) }),
	windows.NewCallback(releaseDelegate),
	windows.NewCallback(func(d *delegate, _ uintptr, args *object) uintptr {
		if args == nil {
			return 0
		}
		var value int64 // enum (low 32 bits) or TimeSpan (100 ns ticks)
		if int32(args.call(6, uintptr(unsafe.Pointer(&value)))) < 0 {
			return 0
		}
		action, ms := mediaSeek, int(value/10000)
		if d.iid == buttonIID {
			switch value {
			case 0:
				action = mediaPlay
			case 1:
				action = mediaPause
			case 2:
				action = stopMedia
			case 4:
				action, ms = mediaSkip, 10000
			case 5:
				action, ms = mediaSkip, -10000
			default:
				return 0
			}
		}
		if enqueue(d.q, action, min(max(ms, -10000), math.MaxInt32)) {
			win32.Wake(d.hwnd)
		}
		return 0
	}),
}

type subscription struct {
	token  int64
	active bool
}

func (s *transportSession) subscribe(o *object, slot int, iid windows.GUID, sub *subscription) error {
	d := &delegate{table: &delegateTable, iid: iid, hwnd: s.hwnd, q: s.requests}
	d.refs.Store(1)
	d.pin.Pin(d)
	delegates.Store(d, struct{}{})
	defer releaseDelegate(d)
	err := check("subscribe media controls", o.call(slot, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&sub.token))))
	sub.active = err == nil
	return err
}

func hstring(value string) (uintptr, error) {
	text, err := windows.UTF16FromString(value)
	if err != nil {
		return 0, err
	}
	var h uintptr
	hr, _, _ := createHString.Call(uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), uintptr(unsafe.Pointer(&h)))
	return h, check("WindowsCreateString", hr)
}

func (s *transportSession) open() error {
	hr, _, _ := roInit.Call(0) // RO_INIT_SINGLETHREADED
	if err := check("RoInitialize", hr); err != nil {
		return err
	}
	s.initialized = true
	name, err := hstring("Windows.Media.SystemMediaTransportControls")
	if err != nil {
		return err
	}
	defer deleteHString.Call(name)
	interop := guid("ddb0472d-c911-4a1f-86d9-dc3d71a95f5a")
	var factory *object
	hr, _, _ = roFactory.Call(name, uintptr(unsafe.Pointer(&interop)), uintptr(unsafe.Pointer(&factory)))
	if err := check("SMTC activation", hr); err != nil {
		return err
	}
	defer factory.release()
	iid := guid("99fa3ff4-1742-42a6-902e-087d41f965ec")
	if err := check("GetForWindow", factory.call(6, s.hwnd, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&s.controls)))); err != nil {
		return err
	}
	if err := s.subscribe(s.controls, 32, buttonIID, &s.button); err != nil {
		return err
	}
	for _, slot := range []int{13, 15, 17, 21, 23, 11} { // play, stop, pause, fast forward, rewind, enable
		if err := check("enable media controls", s.controls.call(slot, 1)); err != nil {
			return err
		}
	}
	// No source path, URL, credentials or application-supplied title.
	var updater *object
	if int32(s.controls.call(8, uintptr(unsafe.Pointer(&updater)))) >= 0 && updater != nil {
		defer updater.release()
		updater.call(7, 2) // MediaPlaybackType_Video
		var properties *object
		if int32(updater.call(13, uintptr(unsafe.Pointer(&properties)))) >= 0 && properties != nil {
			defer properties.release()
			if title, err := hstring("Video"); err == nil {
				properties.call(7, title)
				deleteHString.Call(title)
			}
		}
		updater.call(17)
	}
	// Older Windows versions can provide buttons without a seek timeline.
	s.extended, _ = s.controls.query(guid("ea98d2f6-7f3c-4af2-a586-72889808efb1"))
	if s.extended != nil {
		s.subscribe(s.extended, 13, positionIID, &s.position)
		if name, err := hstring("Windows.Media.SystemMediaTransportControlsTimelineProperties"); err == nil {
			roActivate.Call(name, uintptr(unsafe.Pointer(&s.timeline)))
			deleteHString.Call(name)
		}
	}
	return nil
}

func (s *transportSession) publish(state backend.VideoState, speed float32) {
	if !s.attempted && state.Ready && state.Err == nil {
		s.attempted = true
		s.err = s.open()
		if s.err != nil {
			s.close()
		}
	}
	if s.controls == nil {
		return
	}
	status := uintptr(4) // paused
	switch {
	case state.Err != nil || state.Ended:
		status = 2
	case state.Buffering:
		status = 1
	case state.Playing:
		status = 3
	}
	changed := status != s.status || speed != s.speed
	if status != s.status {
		s.controls.call(7, status)
		s.status = status
	}
	if s.extended != nil && speed != s.speed {
		s.extended.call(11, uintptr(math.Float64bits(float64(speed))))
		s.speed = speed
	}
	if s.timeline == nil || state.Duration <= 0 {
		return
	}
	if !changed && !state.Seeking && (state.Position == s.last || state.Playing && (state.Position-s.last).Abs() < time.Second) {
		return
	}
	s.last = state.Position
	end := uintptr(state.Duration / 100)
	s.timeline.call(9, end)
	s.timeline.call(13, end)
	s.timeline.call(15, uintptr(min(state.Position, state.Duration)/100))
	s.extended.call(12, uintptr(unsafe.Pointer(s.timeline)))
}

func (s *transportSession) close() {
	if s.position.active {
		s.extended.call(14, uintptr(s.position.token))
		s.position.active = false
	}
	if s.button.active {
		s.controls.call(33, uintptr(s.button.token))
		s.button.active = false
	}
	if s.controls != nil {
		s.controls.call(7, 0)
		s.controls.call(11, 0)
	}
	s.timeline.release()
	s.extended.release()
	s.controls.release()
	s.timeline, s.extended, s.controls = nil, nil, nil
	if s.initialized {
		roDone.Call()
		s.initialized = false
	}
}
