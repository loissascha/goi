// Package sound plays short PCM WAV clips on the default desktop audio device.
// Playback is independent of Goi windows and needs no frame callbacks.
package sound

import (
	"context"
	"errors"
	"math"
	"os"
	"sync"
	"sync/atomic"
)

// Sound is a reusable clip. Methods are safe to call from different goroutines.
// Do not copy a Sound. Use separate Sounds for overlapping playback.
type Sound struct {
	mu     sync.Mutex
	clip   wave
	loop   atomic.Bool
	gain   atomic.Uint32
	cancel context.CancelFunc
	done   chan struct{}
	err    error // written by the worker, read after done closes
}

// Load reads a WAV file into memory without opening the audio device.
func Load(path string) (*Sound, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return decode(b)
}

// LoadBytes loads a WAV file, for example from go:embed. It copies the data.
func LoadBytes(data []byte) (*Sound, error) {
	return decode(append([]byte(nil), data...))
}

func decode(data []byte) (*Sound, error) {
	w, err := parse(data)
	if err != nil {
		return nil, err
	}
	s := &Sound{clip: w}
	s.SetVolume(1)
	return s, nil
}

// Play plays a file once. Playback resources are released automatically.
func Play(path string) error {
	s, err := Load(path)
	if err != nil {
		return err
	}
	return s.Play()
}

// SetLoop enables repetition. Disabling it lets the current pass finish.
func (s *Sound) SetLoop(loop bool) { s.loop.Store(loop) }

// SetVolume sets linear gain, clamped to [0,1]. The default is 1.
func (s *Sound) SetVolume(volume float32) {
	if !(volume > 0) {
		volume = 0
	}
	s.gain.Store(math.Float32bits(min(volume, 1)))
}

func (s *Sound) volume() float32 { return math.Float32frombits(s.gain.Load()) }

// Play starts or restarts the clip. It waits for device setup, not completion.
func (s *Sound) Play() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stop()
	if s.clip.data == nil {
		return errors.New("sound: closed or uninitialized")
	}
	ctx, cancel := context.WithCancel(context.Background())
	run, err := s.open(ctx)
	if err != nil {
		cancel()
		return err
	}
	s.cancel = cancel
	s.done = make(chan struct{})
	go func() {
		defer close(s.done)
		defer cancel()
		err := run()
		if ctx.Err() != nil {
			err = nil
		}
		s.err = err
	}()
	return nil
}

// Playing reports whether playback is active.
func (s *Sound) Playing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.done:
		return false
	default:
		return s.done != nil
	}
}

// Err reports a playback error after the most recent successful start.
func (s *Sound) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.done:
		return s.err
	default:
		return nil
	}
}

// Stop ends playback and releases the device. The clip can be played again.
func (s *Sound) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stop()
}

func (s *Sound) stop() {
	if s.cancel != nil {
		s.cancel()
		<-s.done
		s.cancel = nil
	}
}

// Close stops playback and releases the clip. Repeated calls are safe.
func (s *Sound) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stop()
	s.clip = wave{}
	return nil
}
