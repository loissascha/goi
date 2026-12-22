//go:build cgo

package sound

/*
#cgo LDFLAGS: -framework AudioToolbox -framework AVFoundation -framework Foundation -framework UIKit
#include <AudioToolbox/AudioToolbox.h>
int goiMicrophone(int enable);
void goiRequestMic(uintptr_t token);
void goiEndMicrophone(void);
int goiSoundBackground(int enable);
void goiObserveSession(void);
extern void goiAudioReturned(uintptr_t, void *);
static void output(void *user, AudioQueueRef q, AudioQueueBufferRef b) {
    goiAudioReturned((uintptr_t)q, b);
}
static void input(void *user, AudioQueueRef q, AudioQueueBufferRef b,
                  const AudioTimeStamp *time, UInt32 n, const AudioStreamPacketDescription *packets) {
    output(user, q, b);
}
static int newQueue(void *format, int capture, uintptr_t *out) {
    AudioQueueRef q = NULL;
    OSStatus status = capture ?
        AudioQueueNewInput(format,input,NULL,NULL,NULL,0,&q) :
        AudioQueueNewOutput(format,output,NULL,NULL,NULL,0,&q);
    *out = (uintptr_t)q;
    return status;
}
static int allocBuffer(uintptr_t q, unsigned n, void **out) {
    return AudioQueueAllocateBuffer((AudioQueueRef)q,n,(AudioQueueBufferRef *)out);
}
static int submitBuffer(uintptr_t q, void *b) {
    return AudioQueueEnqueueBuffer((AudioQueueRef)q,b,0,NULL);
}
static int startQueue(uintptr_t q) { return AudioQueueStart((AudioQueueRef)q,NULL); }
static int freeQueue(uintptr_t q) { return AudioQueueDispose((AudioQueueRef)q,true); }
*/
import "C"

import (
	"context"
	"errors"
	"runtime/cgo"
	"sync"
	"sync/atomic"
	"unsafe"
)

//export goiAudioReturned
func goiAudioReturned(q C.uintptr_t, b unsafe.Pointer) {
	returned(0, uintptr(q), (*audioBuffer)(b))
}

func bindAudio() error {
	create = func(f *audioFormat, _, _, _, _ uintptr, _ uint32, q *uintptr) int32 {
		return int32(C.newQueue(unsafe.Pointer(f), 0, (*C.uintptr_t)(unsafe.Pointer(q))))
	}
	createInput = func(f *audioFormat, _, _, _, _ uintptr, _ uint32, q *uintptr) int32 {
		return int32(C.newQueue(unsafe.Pointer(f), 1, (*C.uintptr_t)(unsafe.Pointer(q))))
	}
	allocate = func(q uintptr, n uint32, b **audioBuffer) int32 {
		return int32(C.allocBuffer(C.uintptr_t(q), C.uint(n), (*unsafe.Pointer)(unsafe.Pointer(b))))
	}
	enqueue = func(q uintptr, b *audioBuffer, _ uint32, _ uintptr) int32 {
		return int32(C.submitBuffer(C.uintptr_t(q), unsafe.Pointer(b)))
	}
	start = func(q, _ uintptr) int32 { return int32(C.startQueue(C.uintptr_t(q))) }
	dispose = func(q uintptr, _ uint8) int32 { return int32(C.freeQueue(C.uintptr_t(q))) }
	return nil
}

var recording atomic.Bool

var lifecycle struct {
	sync.Mutex
	once   sync.Once
	hidden bool
	done   chan struct{}
}

//export goiAudioHidden
func goiAudioHidden(hidden C.int) {
	lifecycle.Lock()
	defer lifecycle.Unlock()
	if hidden != 0 && !lifecycle.hidden && lifecycle.done != nil {
		close(lifecycle.done)
	}
	if hidden == 0 {
		lifecycle.done = nil
	}
	lifecycle.hidden = hidden != 0
}

func foreground() <-chan struct{} {
	lifecycle.once.Do(func() { C.goiObserveSession() })
	lifecycle.Lock()
	defer lifecycle.Unlock()
	if lifecycle.done == nil {
		lifecycle.done = make(chan struct{})
		if lifecycle.hidden {
			close(lifecycle.done)
		}
	}
	return lifecycle.done
}

func (s *Sound) open(ctx context.Context) (func() error, error) {
	if s.background {
		if C.goiSoundBackground(1) == 0 {
			return nil, errors.New("sound: iOS background audio session unavailable")
		}
		run, err := s.openOutput(ctx)
		if err != nil {
			C.goiSoundBackground(0)
			return nil, err
		}
		return func() error { defer C.goiSoundBackground(0); return run() }, nil
	}
	done := foreground()
	child, cancel := context.WithCancel(ctx)
	run, err := s.openOutput(child)
	if err != nil {
		cancel()
		return nil, err
	}
	return func() error {
		defer cancel()
		go func() {
			select {
			case <-done:
				cancel()
			case <-child.Done():
			}
		}()
		return run()
	}, nil
}

//export goiMicPermission
func goiMicPermission(token C.uintptr_t) {
	h := cgo.Handle(token)
	close(h.Value().(chan struct{}))
	h.Delete()
}

func inputDevices() ([]InputDevice, error) {
	if C.goiMicrophone(0) == 0 {
		return nil, errors.New("sound: build with goi-ios -microphone and a usage description")
	}
	return []InputDevice{{ID: "default", Name: "System input"}}, nil
}

func (in *Input) openInput(o InputOptions) (func(), error) {
	if _, err := inputDevices(); err != nil {
		return nil, err
	}
	if o.DeviceID != "" && o.DeviceID != "default" {
		return nil, errors.New("sound: unknown iOS input")
	}
	if !recording.CompareAndSwap(false, true) {
		return nil, errors.New("sound: microphone already in use")
	}
	permission := make(chan struct{})
	hidden := foreground()
	C.goiRequestMic(C.uintptr_t(cgo.NewHandle(permission)))
	return in.runCapture(func(done <-chan struct{}) error {
		defer recording.Store(false)
		select {
		case <-done:
			return nil
		case <-hidden:
			return errors.New("sound: microphone interrupted")
		case <-permission:
		}
		if C.goiMicrophone(1) == 0 {
			return errors.New("sound: microphone permission denied or audio session unavailable")
		}
		defer C.goiEndMicrophone()
		stop, err := in.openQueue(o, nil)
		if err != nil {
			return err
		}
		defer stop()
		select {
		case <-done:
			return nil
		case <-hidden:
			return errors.New("sound: microphone interrupted")
		}
	}), nil
}
