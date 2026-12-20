//go:build darwin && !ios

package sound

import (
	"bytes"
	"errors"
	"fmt"
	"time"
	"unsafe"
)

const (
	coreAudio      = "/System/Library/Frameworks/CoreAudio.framework/CoreAudio"
	coreFoundation = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
)

type audioAddress struct{ selector, scope, element uint32 }

var (
	inputCallback    uintptr
	createInput      func(*audioFormat, uintptr, uintptr, uintptr, uintptr, uint32, *uintptr) int32
	setQueueProperty func(uintptr, uint32, unsafe.Pointer, uint32) int32
	propertySize     func(uint32, *audioAddress, uint32, uintptr, *uint32) int32
	propertyData     func(uint32, *audioAddress, uint32, uintptr, *uint32, unsafe.Pointer) int32
	stringBytes      func(uintptr, *byte, uintptr, uint32) uint8
	releaseString    func(uintptr)
)

// AudioQueueInputCallback includes a timestamp and packet metadata after
// the buffer. PCM frame boundaries are implicit in the negotiated format.
func captured(user, q uintptr, b *audioBuffer, _ uintptr, _ uint32, _ uintptr) {
	returned(user, q, b)
}

func audioString(id, selector uint32) (uintptr, string, error) {
	var ref uintptr
	size := uint32(unsafe.Sizeof(ref))
	addr := audioAddress{selector, 0x676c6f62, 0} // glob
	if code := propertyData(id, &addr, 0, 0, &size, unsafe.Pointer(&ref)); code != 0 || ref == 0 {
		return 0, "", fmt.Errorf("sound: Core Audio string property: %d", code)
	}
	var buf [4096]byte
	if stringBytes(ref, &buf[0], uintptr(len(buf)), 0x08000100) == 0 {
		releaseString(ref)
		return 0, "", errors.New("sound: invalid Core Audio device string")
	}
	return ref, string(buf[:bytes.IndexByte(buf[:], 0)]), nil
}

// Enumerate input-capable devices and optionally bind a queue to its UID.
func macInputs(q uintptr, wanted string) ([]InputDevice, error) {
	addr := audioAddress{0x64657623, 0x676c6f62, 0} // dev#, glob
	var size uint32
	if code := propertySize(1, &addr, 0, 0, &size); code != 0 {
		return nil, fmt.Errorf("sound: Core Audio device list: %d", code)
	}
	ids := make([]uint32, size/4)
	if len(ids) > 0 {
		if code := propertyData(1, &addr, 0, 0, &size, unsafe.Pointer(&ids[0])); code != 0 {
			return nil, fmt.Errorf("sound: Core Audio devices: %d", code)
		}
	}
	var devices []InputDevice
	for _, id := range ids[:size/4] {
		streams := audioAddress{0x73746d23, 0x696e7074, 0} // stm#, inpt
		var n uint32
		if propertySize(id, &streams, 0, 0, &n) != 0 || n == 0 {
			continue
		}
		ref, uid, err := audioString(id, 0x75696420) // uid
		if err != nil {
			return nil, err
		}
		if wanted != "" && uid == wanted {
			code := setQueueProperty(q, 0x61716364, unsafe.Pointer(&ref), uint32(unsafe.Sizeof(ref))) // aqcd
			releaseString(ref)
			if code != 0 {
				return nil, fmt.Errorf("sound: AudioQueueSetProperty: %d", code)
			}
			return nil, nil
		}
		releaseString(ref)
		if wanted != "" {
			continue
		}
		ref, name, err := audioString(id, 0x6c6e616d) // lnam
		if err != nil {
			return nil, err
		}
		releaseString(ref)
		devices = append(devices, InputDevice{ID: uid, Name: name})
	}
	if wanted != "" {
		return nil, errors.New("sound: Core Audio input unavailable")
	}
	return devices, nil
}

func inputDevices() ([]InputDevice, error) {
	if err := loadAudio(); err != nil {
		return nil, err
	}
	return macInputs(0, "")
}

func (in *Input) openInput(o InputOptions) (func(), error) {
	if err := loadAudio(); err != nil {
		return nil, err
	}
	frame := uint32(2 * o.Channels)
	f := audioFormat{float64(o.SampleRate), 0x6c70636d, 12, frame, 1, frame, uint32(o.Channels), 16, 0}
	var q uintptr
	if code := createInput(&f, inputCallback, 0, 0, 0, 0, &q); code != 0 {
		return nil, fmt.Errorf("sound: AudioQueueNewInput: %d", code)
	}
	buffers := make(chan *audioBuffer, 4)
	queues.Store(q, buffers)
	release := func() { queues.Delete(q); dispose(q, 1) }
	if o.DeviceID != "" {
		if _, err := macInputs(q, o.DeviceID); err != nil {
			release()
			return nil, err
		}
	}
	for range cap(buffers) {
		var b *audioBuffer
		if code := allocate(q, uint32(max(1, o.SampleRate/100))*frame, &b); code != 0 {
			release()
			return nil, fmt.Errorf("sound: AudioQueueAllocateBuffer: %d", code)
		}
		if code := enqueue(q, b, 0, 0); code != 0 {
			release()
			return nil, fmt.Errorf("sound: AudioQueueEnqueueBuffer: %d", code)
		}
	}
	if code := start(q, 0); code != 0 {
		release()
		return nil, fmt.Errorf("sound: AudioQueueStart input: %d", code)
	}
	return in.runCapture(func(stop <-chan struct{}) error {
		defer release()
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-stop:
				return nil
			case <-timer.C:
				return errors.New("sound: AudioQueue input stalled")
			case b := <-buffers:
				if b.size > b.capacity || b.size%frame != 0 {
					return errors.New("sound: invalid AudioQueue input buffer")
				}
				if b.size > 0 {
					in.push(unsafe.Slice((*int16)(unsafe.Pointer(b.data)), b.size/2))
					timer.Reset(5 * time.Second)
				}
				if code := enqueue(q, b, 0, 0); code != 0 {
					return fmt.Errorf("sound: AudioQueueEnqueueBuffer: %d", code)
				}
			}
		}
	}), nil
}
