//go:build amd64 && !sdl3 && !gogpu

package video

import (
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/loissascha/goi/internal/backend"
	"golang.org/x/sys/windows"
)

var (
	mf           = windows.NewLazySystemDLL("mfplat.dll")
	startup      = mf.NewProc("MFStartup")
	shutdown     = mf.NewProc("MFShutdown")
	attributes   = mf.NewProc("MFCreateAttributes")
	createCOM    = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	automation   = windows.NewLazySystemDLL("oleaut32.dll")
	allocString  = automation.NewProc("SysAllocString")
	freeString   = automation.NewProc("SysFreeString")
	clearVariant = windows.NewLazySystemDLL("ole32.dll").NewProc("PropVariantClear")
)

func guid(s string) windows.GUID {
	g, err := windows.GUIDFromString("{" + s + "}")
	if err != nil {
		panic(err)
	}
	return g
}

func check(op string, hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("video: %s: HRESULT 0x%08x", op, uint32(hr))
	}
	return nil
}

type object struct{ methods *[128]uintptr }

// COM slots from mfmediaengine.h and mfobjects.h. Windows amd64 SyscallN
// passes floating point argument bits in XMM registers and returns XMM0 in r2.
//
//go:uintptrescapes
func (o *object) call(slot int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.methods[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return r
}

func (o *object) release() {
	if o != nil {
		o.call(2)
	}
}
func (o *object) query(iid windows.GUID) (*object, error) {
	var out *object
	hr := o.call(0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&out)))
	return out, check("QueryInterface", hr)
}

func (o *object) number(slot int) float64 {
	_, bits, _ := syscall.SyscallN(o.methods[slot], uintptr(unsafe.Pointer(o)))
	return math.Float64frombits(uint64(bits))
}

func (o *object) clock(slot int) time.Duration {
	seconds := o.number(slot)
	if seconds > 0 && seconds < float64(math.MaxInt64)/1e9 {
		return time.Duration(seconds * 1e9)
	}
	return 0
}

// The engine requires an IMFMediaEngineNotify. Use a stateless, immortal
// singleton: callbacks on MF worker threads never touch UI or player state.
var notifyTable = [...]uintptr{
	windows.NewCallback(func(self uintptr, iid *windows.GUID, out *uintptr) uintptr {
		if *iid != guid("00000000-0000-0000-c000-000000000046") && *iid != guid("fee7c112-e776-42b5-9bbf-0048524e2bd5") {
			*out = 0
			return 0x80004002
		}
		*out = self
		return 0
	}),
	windows.NewCallback(func(uintptr) uintptr { return 2 }),
	windows.NewCallback(func(uintptr) uintptr { return 1 }),
	windows.NewCallback(func(_ uintptr, event, param, _ uintptr) uintptr {
		if event == 1008 {
			windows.SetEvent(windows.Handle(param))
		}
		return 0
	}),
}
var notify = &notifyTable

type engine struct {
	media          *object
	releaseRuntime func()
	streams        []int
	audio          backend.AudioSelection
	serial         int32
	playing        bool
	volume, speed  float32
	network        bool
	progress       time.Time
	lastPosition   time.Duration
	timeout        error
}

func (e *engine) close() {
	if e.media != nil {
		e.media.call(33)
		e.media.call(42)
		e.media.release()
	}
	if e.releaseRuntime != nil {
		e.releaseRuntime()
	}
	*e = engine{}
}

func startMedia() (func(), error) {
	for _, proc := range []*windows.LazyProc{startup, shutdown, attributes} {
		if err := proc.Find(); err != nil {
			return nil, fmt.Errorf("video: Media Foundation unavailable: %w", err)
		}
	}
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return nil, err
	}
	hr, _, _ := startup.Call(0x20070, 0)
	if err := check("MFStartup", hr); err != nil {
		windows.CoUninitialize()
		return nil, err
	}
	return func() { shutdown.Call(); windows.CoUninitialize() }, nil
}

func (e *engine) open(hwnd uintptr, source string) error {
	var err error
	e.releaseRuntime, err = startMedia()
	if err != nil {
		return err
	}
	return e.create(hwnd, source)
}

func (e *engine) create(hwnd uintptr, source string) error {
	var factory, a, base *object
	cls := guid("b44392da-499b-446b-a4cb-005fead0e6d5")
	iid := guid("4d645ace-26aa-4688-9be1-df3516990b93")
	hr, _, _ := createCOM.Call(uintptr(unsafe.Pointer(&cls)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&factory)))
	if err := check("Media Engine factory", hr); err != nil {
		return err
	}
	defer factory.release()
	hr, _, _ = attributes.Call(uintptr(unsafe.Pointer(&a)), 2)
	if err := check("MFCreateAttributes", hr); err != nil {
		return err
	}
	defer a.release()
	callback := guid("c60381b8-83a4-41f8-a3d0-de05076849a9")
	window := guid("d988879b-67c9-4d92-baa7-6eadd446039d")
	if err := check("callback", a.call(27, uintptr(unsafe.Pointer(&callback)), uintptr(unsafe.Pointer(&notify)))); err != nil {
		return err
	}
	if err := check("playback HWND", a.call(22, uintptr(unsafe.Pointer(&window)), hwnd)); err != nil {
		return err
	}
	if err := check("CreateInstance", factory.call(3, 0, uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(&base)))); err != nil {
		return err
	}
	defer base.release()
	var err error
	e.media, err = base.query(guid("83015ead-b1e6-40d0-a98a-37145ffe1ad1"))
	if err != nil {
		return err
	}
	return e.setSource(source)
}

func (e *engine) setSource(source string) error {
	// SetSource retains the native video output. Invalidate all per-source
	// state, including gain/rate: the previous player may have muted it.
	*e = engine{media: e.media, releaseRuntime: e.releaseRuntime, volume: -1}
	if filepath.IsAbs(source) {
		path := filepath.ToSlash(source)
		if !strings.HasPrefix(path, "//") {
			path = "/" + path
		}
		source = (&url.URL{Scheme: "file", Path: path}).String()
	}
	p, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	b, _, _ := allocString.Call(uintptr(unsafe.Pointer(p)))
	if b == 0 {
		return fmt.Errorf("video: could not allocate source")
	}
	defer freeString.Call(b)
	e.network = !strings.HasPrefix(source, "file:")
	e.progress = time.Now()
	return check("SetSource", e.media.call(6, b))
}

func (e *engine) update(c backend.Video) (s backend.VideoState) {
	if e.timeout != nil {
		return backend.VideoState{Err: e.timeout}
	}
	wasPlaying, serial := e.playing, e.serial
	s = e.poll(c)
	if e.network && s.Err == nil {
		now := time.Now()
		if s.Ready && !c.Play && !s.Seeking || s.Ended || s.Position != e.lastPosition || wasPlaying != e.playing || serial != e.serial {
			e.progress = now
			e.lastPosition = s.Position
		} else if now.Sub(e.progress) > 20*time.Second {
			// A server closing a partial response can leave the engine
			// preparing indefinitely without an error event. Stop its I/O.
			e.media.call(42)
			e.media.release()
			e.media = nil
			e.timeout = fmt.Errorf("video: stream made no progress for 20 seconds")
			s = backend.VideoState{Err: e.timeout, Position: s.Position, Duration: s.Duration}
		}
	}
	return s
}

func (e *engine) poll(c backend.Video) (s backend.VideoState) {
	m := e.media
	var problem *object
	if err := check("GetError", m.call(3, uintptr(unsafe.Pointer(&problem)))); err != nil {
		s.Err = err
		return
	}
	if problem != nil {
		defer problem.release()
		s.Err = fmt.Errorf("video: Media Engine error %d (0x%08x)", uint16(problem.call(3)), uint32(problem.call(4)))
		return
	}
	if e.volume != c.Volume {
		s.Err = check("SetVolume", m.call(37, uintptr(math.Float64bits(float64(c.Volume)))))
		if s.Err != nil {
			return
		}
		e.volume = c.Volume
	}
	ready := uint16(m.call(14))
	s.Position = c.Seek
	if ready < 1 {
		return
	}
	s.Duration = m.clock(19)
	s.Ready = ready >= 2
	if !s.Ready {
		s.Buffering = true
		if e.serial == c.Serial {
			s.Position = m.clock(16)
		}
		if e.playing && !c.Play {
			s.Err = check("Pause", m.call(33))
			e.playing = false
		}
		return
	}
	s.Audio = e.tracks(c.AudioID)
	s.Seeking = uint32(m.call(15)) != 0
	if !s.Seeking {
		s.Position = m.clock(16)
	}
	if e.serial == c.Serial && !s.Seeking && uint32(m.call(27)) != 0 {
		s.Ended = true
		if s.Duration > 0 {
			s.Position = s.Duration
		}
		e.playing = false
		return
	}
	// Play can reset the rate and seek when a track was just changed.
	// Apply the requested rate and serial after the transport transition.
	if c.Play != e.playing {
		if c.Play {
			s.Err = check("Play", m.call(32))
		} else {
			s.Err = check("Pause", m.call(33))
		}
		if s.Err != nil {
			return
		}
		e.playing = c.Play
	}
	if e.speed != c.Speed || m.number(23) != float64(c.Speed) {
		s.Err = check("SetPlaybackRate", m.call(24, uintptr(math.Float64bits(float64(c.Speed)))))
		if s.Err != nil {
			return
		}
		e.speed = c.Speed
	}
	if e.serial != c.Serial {
		s.Err = check("SetCurrentTime", m.call(17, uintptr(math.Float64bits(c.Seek.Seconds()))))
		if s.Err != nil {
			return
		}
		e.serial = c.Serial
		s.Seeking = true
		s.Position = c.Seek
	}
	s.Playing = e.playing && uint32(m.call(20)) == 0
	s.Buffering = e.playing && ready < 3
	return
}

type variant struct {
	kind  uint16
	_     [3]uint16
	value unsafe.Pointer
	_     uintptr
}

func (m *object) attribute(stream int, key windows.GUID) string {
	var v variant
	if int32(m.call(55, uintptr(stream), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&v)))) < 0 {
		return ""
	}
	defer clearVariant.Call(uintptr(unsafe.Pointer(&v)))
	switch v.kind {
	case 72:
		return (*windows.GUID)(v.value).String()
	case 31:
		return windows.UTF16PtrToString((*uint16)(v.value))
	}
	return ""
}

func (e *engine) tracks(id int) backend.AudioSelection {
	m := e.media
	if e.streams == nil {
		var count uint32
		if err := check("GetNumberOfStreams", m.call(54, uintptr(unsafe.Pointer(&count)))); err != nil {
			return backend.AudioSelection{Err: err}
		}
		e.streams = []int{}
		for i := range int(count) {
			if m.attribute(i, guid("48eba18e-f8c9-4687-bf11-0a74c9f96a8f")) != "{73647561-0000-0010-8000-00AA00389B71}" {
				continue
			}
			e.streams = append(e.streams, i)
			e.audio.Options = append(e.audio.Options, backend.AudioOption{
				Language: m.attribute(i, guid("00af2180-bdc2-423c-abca-f503593bc121")),
				Label:    m.attribute(i, guid("4f1b099d-d314-41e5-a781-7fefaa4c501f")),
			})
		}
	}
	if id > 0 && id <= len(e.streams) && id != e.audio.Selected {
		for j, i := range e.streams {
			var on uintptr
			if j+1 == id {
				on = 1
			}
			e.audio.Err = check("SetStreamSelection", m.call(57, uintptr(i), on))
			if e.audio.Err != nil {
				return e.audio
			}
		}
		e.audio.Err = check("ApplyStreamSelections", m.call(58))
	}
	e.audio.Selected = 0
	for j, i := range e.streams {
		var on int32
		if int32(m.call(56, uintptr(i), uintptr(unsafe.Pointer(&on)))) >= 0 && on != 0 {
			e.audio.Selected = j + 1
		}
	}
	return e.audio
}
