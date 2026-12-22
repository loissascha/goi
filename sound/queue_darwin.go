//go:build darwin && (!ios || cgo)

package sound

import (
	"errors"
	"fmt"
	"time"
	"unsafe"
)

var (
	inputCallback uintptr
	createInput   func(*audioFormat, uintptr, uintptr, uintptr, uintptr, uint32, *uintptr) int32
)

func (in *Input) openQueue(o InputOptions, selectDevice func(uintptr, string) ([]InputDevice, error)) (func(), error) {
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
	if o.DeviceID != "" && selectDevice != nil {
		if _, err := selectDevice(q, o.DeviceID); err != nil {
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
