//go:build cgo

package sound

/*
#include "audio_android.h"
static void initPlayback(JNIEnv *e, jclass cls) {
    initAudio(e, cls, "playback");
}
static int playback(int op, int id, int rate, int channels, void *data, int size) {
    return audioCall(op, id, rate, channels, data, size);
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unsafe"
)

//export Java_io_goi_GoiActivity_initPlayback
func Java_io_goi_GoiActivity_initPlayback(env *C.JNIEnv, cls C.jclass) {
	C.initPlayback(env, cls)
}

func playbackError(code C.int) error {
	switch code {
	case -100:
		return errors.New("sound: playback interrupted; restart to resume")
	case -5:
		return errors.New("sound: Android playback requires the Goi Activity")
	case -4:
		return errors.New("sound: Android background playback unavailable or already in use")
	}
	return fmt.Errorf("sound: Android AudioTrack failed: %d", code)
}

func (s *Sound) open(ctx context.Context) (func() error, error) {
	w := s.clip
	var background C.int
	if s.background {
		background = 1
	}
	id := C.playback(0, background, C.int(w.rate), C.int(w.channels), nil, 0)
	if id == -3 {
		return nil, errors.New("sound: Android audio focus denied")
	}
	if id <= 0 {
		return nil, playbackError(id)
	}
	return func() error {
		defer C.playback(3, id, 0, 0, nil, 0)
		frame := 2 * w.channels
		buf := make([]byte, max(1, w.rate/50)*frame)
		pos := s.startByte
		var submitted int64
		var pending []byte
		last := time.Now()
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		waitPaused := func() {
			select {
			case <-ctx.Done():
			case <-time.After(100 * time.Millisecond):
			}
			last = time.Now()
		}
		for ctx.Err() == nil {
			if len(pending) == 0 {
				n := s.fill(buf, &pos)
				if n == 0 {
					break
				}
				pending = buf[:n]
			}
			n := C.playback(1, id, 0, 0, unsafe.Pointer(&pending[0]), C.int(len(pending)))
			if n == -101 { // paused by the system media controls
				waitPaused()
				continue
			}
			if n < 0 || int(n) > len(pending) || int(n)%frame != 0 {
				return playbackError(n)
			}
			if n > 0 {
				last = time.Now()
				pending = pending[n:]
				submitted += int64(int(n) / frame)
				cursor := pos
				if s.stream == nil && len(pending) > 0 {
					// Back up over unaccepted frames, including loop wraps.
					cursor -= len(pending) * w.bits / 16
					if cursor < 0 {
						cursor = cursor%len(w.pcm) + len(w.pcm)
					}
				}
				s.submittedBlock(int(n), cursor)
				continue
			}
			if time.Since(last) > 5*time.Second {
				return errors.New("sound: Android AudioTrack stalled")
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-tick.C:
			}
		}
		// Short clips may not reach the device's startup threshold. Submit
		// silence until the head passes the last real sample, without moving
		// the public clip cursor or waiting for the silence to drain.
		clear(buf)
		for ctx.Err() == nil {
			switch code := C.playback(2, id, C.int(submitted), 0, nil, 0); code {
			case 1:
				return nil
			case 0:
			case -101:
				waitPaused()
				continue
			default:
				return playbackError(code)
			}
			if time.Since(last) > 5*time.Second {
				return errors.New("sound: Android AudioTrack drain stalled")
			}
			if n := C.playback(1, id, 0, 0, unsafe.Pointer(&buf[0]), C.int(len(buf))); n < 0 && n != -101 {
				return playbackError(n)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-tick.C:
			}
		}
		return ctx.Err()
	}, nil
}
