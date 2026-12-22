//go:build darwin && (!ios || cgo)

package sound

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
	"unsafe"
)

const audioToolbox = "/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox"

// AudioStreamBasicDescription and the leading fields of AudioQueueBuffer.
type audioFormat struct {
	rate                                                                           float64
	format, flags, packetBytes, packetFrames, frameBytes, channels, bits, reserved uint32
}
type audioBuffer struct {
	capacity uint32
	data     *byte
	size     uint32
}

var (
	loadAudio = sync.OnceValue(bindAudio)
	queues    sync.Map
	callback  uintptr
	create    func(*audioFormat, uintptr, uintptr, uintptr, uintptr, uint32, *uintptr) int32
	allocate  func(uintptr, uint32, **audioBuffer) int32
	enqueue   func(uintptr, *audioBuffer, uint32, uintptr) int32
	start     func(uintptr, uintptr) int32
	dispose   func(uintptr, uint8) int32
)

// The native callback only returns ownership. The Go worker fills buffers.
func returned(_ uintptr, queue uintptr, b *audioBuffer) {
	if ch, ok := queues.Load(queue); ok {
		select {
		case ch.(chan *audioBuffer) <- b:
		default:
		}
	}
}

func (s *Sound) openOutput(ctx context.Context) (func() error, error) {
	return s.controlledOutput(ctx, nil, nil)
}

// Only the queue worker may pause, restart or dispose its native queue.
// Closing the control channel stops even a paused stream.
func (s *Sound) controlledOutput(ctx context.Context, controls <-chan bool, pause func(uintptr) int32) (func() error, error) {
	if err := loadAudio(); err != nil {
		return nil, err
	}
	w := s.clip
	frame := uint32(2 * w.channels)
	f := audioFormat{float64(w.rate), 0x6c70636d, 12, frame, 1, frame, uint32(w.channels), 16, 0} // lpcm, signed and packed
	var q uintptr
	if code := create(&f, callback, 0, 0, 0, 0, &q); code != 0 {
		return nil, fmt.Errorf("sound: AudioQueueNewOutput: %d", code)
	}
	free := make(chan *audioBuffer, 3)
	queues.Store(q, free)
	closeQueue := func() { queues.Delete(q); dispose(q, 1) }
	for range cap(free) {
		var b *audioBuffer
		if code := allocate(q, uint32(max(1, w.rate/50))*frame, &b); code != 0 {
			closeQueue()
			return nil, fmt.Errorf("sound: AudioQueueAllocateBuffer: %d", code)
		}
		free <- b
	}
	return func() error {
		defer closeQueue()
		pos, pending := s.startByte, 0
		unused := cap(free)
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		started := false
		buffers := free
		for {
			select {
			case paused, ok := <-controls:
				if !ok {
					return nil
				}
				if paused == (buffers == nil) {
					continue
				}
				if paused {
					timer.Stop()
					buffers = nil
					if started {
						if code := pause(q); code != 0 {
							return fmt.Errorf("sound: AudioQueuePause: %d", code)
						}
					}
				} else {
					if started {
						if code := start(q, 0); code != 0 {
							return fmt.Errorf("sound: AudioQueueStart: %d", code)
						}
					}
					timer.Reset(5 * time.Second)
					buffers = free
				}
			case <-ctx.Done():
				return nil
			case <-timer.C:
				return errors.New("sound: AudioQueue stalled")
			case b := <-buffers:
				timer.Reset(5 * time.Second)
				if unused > 0 {
					unused--
				} else {
					pending--
				}
				n := s.fill(unsafe.Slice(b.data, b.capacity), &pos)
				if n == 0 {
					if pending == 0 {
						return nil
					}
					continue
				}
				b.size = uint32(n)
				if code := enqueue(q, b, 0, 0); code != 0 {
					return fmt.Errorf("sound: AudioQueueEnqueueBuffer: %d", code)
				}
				pending++
				s.submittedBlock(n, pos)
				if !started && (pending == cap(free) || s.stream == nil && pos == len(w.pcm)) {
					if code := start(q, 0); code != 0 {
						return fmt.Errorf("sound: AudioQueueStart: %d", code)
					}
					started = true
				}
			}
		}
	}, nil
}
