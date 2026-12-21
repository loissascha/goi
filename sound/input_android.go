//go:build cgo

package sound

/*
#include "audio_android.h"
static void initMic(JNIEnv *e, jclass cls) {
    initAudio(e, cls, "microphone");
}
static int mic(int op, int id, int rate, int channels, void *data, int size) {
    return audioCall(op, id, rate, channels, data, size);
}
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync/atomic"
	"time"
	"unsafe"
)

//export Java_io_goi_GoiActivity_initMicrophone
func Java_io_goi_GoiActivity_initMicrophone(env *C.JNIEnv, cls C.jclass) {
	C.initMic(env, cls)
}

var androidRecording atomic.Bool
var missingMic = errors.New("sound: build with goi-android -microphone")

func inputDevices() ([]InputDevice, error) {
	buf := make([]byte, 65536)
	n := C.mic(0, 0, 0, 0, unsafe.Pointer(&buf[0]), C.int(len(buf)))
	if n == -5 {
		return nil, missingMic
	}
	if n < 0 || int(n) > len(buf) {
		return nil, errors.New("sound: cannot list Android inputs")
	}
	var rows [][2]string
	if err := json.Unmarshal(buf[:n], &rows); err != nil {
		return nil, err
	}
	var devices []InputDevice
	for _, r := range rows {
		devices = append(devices, InputDevice{ID: r[0], Name: r[1]})
	}
	return devices, nil
}

func (in *Input) openInput(o InputOptions) (func(), error) {
	var id C.int
	if o.DeviceID != "" {
		n, err := strconv.ParseUint(o.DeviceID, 10, 31)
		if err != nil || n == 0 {
			return nil, errors.New("sound: invalid Android device ID")
		}
		id = C.int(n)
	}
	if !androidRecording.CompareAndSwap(false, true) {
		return nil, errors.New("sound: Android input already in use")
	}
	return in.runCapture(func(stop <-chan struct{}) error {
		defer androidRecording.Store(false)
		defer C.mic(3, 0, 0, 0, nil, 0)
		buf := make([]int16, max(1, o.SampleRate/50)*o.Channels)
		started := false
		last := time.Now()
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return nil
			case <-tick.C:
			}
			if !started {
				code := C.mic(1, id, C.int(o.SampleRate), C.int(o.Channels), nil, 0)
				switch code {
				case 0:
					started = true
					last = time.Now()
				case 1:
					last = time.Now()
				case 2:
					if time.Since(last) > time.Second {
						return errors.New("sound: Android activity paused")
					}
				case -2:
					return errors.New("sound: microphone permission denied")
				case -5:
					return missingMic
				default:
					return fmt.Errorf("sound: AudioRecord setup failed: %d", code)
				}
				continue
			}
			n := int(C.mic(2, 0, 0, 0, unsafe.Pointer(&buf[0]), C.int(2*len(buf))))
			if n == -100 {
				return errors.New("sound: microphone stopped on pause; start again to resume")
			}
			if n < 0 || n > len(buf)*2 || n%(2*o.Channels) != 0 {
				return fmt.Errorf("sound: AudioRecord stopped or read failed: %d", n)
			}
			if n > 0 {
				in.push(buf[:n/2])
				last = time.Now()
			} else if time.Since(last) > 5*time.Second {
				return errors.New("sound: AudioRecord stalled")
			}
		}
	}), nil
}
