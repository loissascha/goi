//go:build darwin && !ios

package sound

import (
	"bytes"
	"errors"
	"fmt"
	"unsafe"
)

const (
	coreAudio      = "/System/Library/Frameworks/CoreAudio.framework/CoreAudio"
	coreFoundation = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
)

type audioAddress struct{ selector, scope, element uint32 }

var (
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
	return in.openQueue(o, macInputs)
}
