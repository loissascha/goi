package sound

import (
	"fmt"
	"runtime"
	"strconv"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	inputCount     = winmm.NewProc("waveInGetNumDevs")
	inputCaps      = winmm.NewProc("waveInGetDevCapsW")
	inputOpen      = winmm.NewProc("waveInOpen")
	inputPrepare   = winmm.NewProc("waveInPrepareHeader")
	inputAdd       = winmm.NewProc("waveInAddBuffer")
	inputStart     = winmm.NewProc("waveInStart")
	inputReset     = winmm.NewProc("waveInReset")
	inputUnprepare = winmm.NewProc("waveInUnprepareHeader")
	inputClose     = winmm.NewProc("waveInClose")
)

func inputDevices() ([]InputDevice, error) {
	if err := winmm.Load(); err != nil {
		return nil, err
	}
	n, _, _ := inputCount.Call()
	var devices []InputDevice
	for i := uintptr(0); i < n; i++ {
		var caps struct {
			manufacturer, product uint16
			version               uint32
			name                  [32]uint16
			formats               uint32
			channels, reserved    uint16
		}
		if code, _, _ := inputCaps.Call(i, uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps)); code != 0 {
			return nil, fmt.Errorf("sound: waveInGetDevCaps: %d", code)
		}
		devices = append(devices, InputDevice{ID: strconv.Itoa(int(i)), Name: windows.UTF16ToString(caps.name[:])})
	}
	return devices, nil
}

func (in *Input) openInput(o InputOptions) (func(), error) {
	if err := winmm.Load(); err != nil {
		return nil, err
	}
	device := uintptr(0xffffffff) // WAVE_MAPPER
	if o.DeviceID != "" {
		id, err := strconv.ParseUint(o.DeviceID, 10, 31)
		if err != nil {
			return nil, fmt.Errorf("sound: invalid WinMM device %q", o.DeviceID)
		}
		device = uintptr(id)
	}
	frame := 2 * o.Channels
	format := waveFormat{1, uint16(o.Channels), uint32(o.SampleRate), uint32(o.SampleRate * frame), uint16(frame), 16, 0}
	var handle uintptr
	if code, _, _ := inputOpen.Call(uintptr(unsafe.Pointer(&handle)), device, uintptr(unsafe.Pointer(&format)), 0, 0, 0); code != 0 {
		return nil, waveOpenError(true, code)
	}
	var pin runtime.Pinner
	var headers [4]waveHeader
	pin.Pin(&headers)
	prepared := 0
	release := func() {
		inputReset.Call(handle)
		for i := 0; i < prepared; i++ {
			inputUnprepare.Call(handle, uintptr(unsafe.Pointer(&headers[i])), unsafe.Sizeof(headers[i]))
		}
		inputClose.Call(handle)
		pin.Unpin()
	}
	add := func(h *waveHeader) error {
		h.recorded = 0
		if code, _, _ := inputAdd.Call(handle, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h)); code != 0 {
			return fmt.Errorf("sound: waveInAddBuffer: %d", code)
		}
		return nil
	}
	for i := range headers {
		h := &headers[i]
		h.length = uint32(max(1, o.SampleRate/100) * frame)
		h.data = &make([]byte, h.length)[0]
		pin.Pin(h.data)
		if code, _, _ := inputPrepare.Call(handle, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h)); code != 0 {
			release()
			return nil, fmt.Errorf("sound: waveInPrepareHeader: %d", code)
		}
		prepared++
		if err := add(h); err != nil {
			release()
			return nil, err
		}
	}
	if code, _, _ := inputStart.Call(handle); code != 0 {
		release()
		return nil, fmt.Errorf("sound: waveInStart: %d", code)
	}
	return in.runCapture(func(stop <-chan struct{}) error {
		defer release()
		tick := time.NewTicker(4 * time.Millisecond)
		defer tick.Stop()
		last, head := time.Now(), 0
		for {
			select {
			case <-stop:
				return nil
			case <-tick.C:
			}
			for range headers {
				h := &headers[head]
				if atomic.LoadUint32(&h.flags)&1 == 0 {
					break
				} // WHDR_DONE
				if err := in.recorded(h); err != nil {
					return err
				}
				if h.recorded != 0 {
					last = time.Now()
				}
				if err := add(h); err != nil {
					return err
				}
				head = (head + 1) % len(headers)
			}
			if time.Since(last) > 5*time.Second {
				return fmt.Errorf("sound: WinMM input stalled")
			}
		}
	}), nil
}

// WinMM can return a partially filled buffer. Only complete frames are
// valid, and the driver owns the memory again as soon as it is requeued.
func (in *Input) recorded(h *waveHeader) error {
	if h.recorded > h.length || h.recorded%uint32(2*in.channels) != 0 || h.recorded > 0 && h.data == nil {
		return fmt.Errorf("sound: invalid WinMM input buffer")
	}
	if h.recorded != 0 {
		in.push(unsafe.Slice((*int16)(unsafe.Pointer(h.data)), h.recorded/2))
	}
	return nil
}
