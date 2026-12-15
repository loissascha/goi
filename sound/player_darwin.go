//go:build darwin && !ios

package sound

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"time"
	"unsafe"
)

const avFoundation = "/System/Library/Frameworks/AVFoundation.framework/AVFoundation"

var loadAudio = sync.OnceValue(loadAVFoundation)

func pool() func() {
	runtime.LockOSThread()
	p := send(class("NSAutoreleasePool"), "new")
	return func() {
		send(p, "drain")
		runtime.UnlockOSThread()
	}
}

func (s *Sound) open(ctx context.Context) (func() error, error) {
	if err := loadAudio(); err != nil {
		return nil, err
	}
	defer pool()()
	b := s.clip.data
	data := send(class("NSData"), "dataWithBytes:length:", uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	runtime.KeepAlive(b)
	player := send(send(class("AVAudioPlayer"), "alloc"), "initWithData:error:", data, 0)
	if player == 0 {
		return nil, errors.New("sound: AVAudioPlayer could not load WAV")
	}
	volume, loop := s.volume(), s.loop.Load()
	setVolume(player, volume)
	setLoop(player, loop)
	if byte(send(player, "play")) == 0 {
		send(player, "release")
		return nil, errors.New("sound: AVAudioPlayer could not start playback")
	}
	return func() error {
		t := time.NewTicker(20 * time.Millisecond)
		defer t.Stop()
		defer func() {
			defer pool()()
			send(player, "stop")
			send(player, "release")
		}()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-t.C:
				drain := pool()
				if v := s.volume(); v != volume {
					setVolume(player, v)
					volume = v
				}
				if l := s.loop.Load(); l != loop {
					setLoop(player, l)
					loop = l
				}
				playing := byte(send(player, "isPlaying")) != 0
				drain()
				if !playing {
					return nil
				}
			}
		}
	}, nil
}

func setLoop(player uintptr, loop bool) {
	var repeats uintptr
	if loop {
		repeats = ^uintptr(0)
	}
	send(player, "setNumberOfLoops:", repeats)
}
