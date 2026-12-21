// Package sound plays WAV clips and PCM streams and captures PCM input.
// Audio is independent of Goi windows and needs no frame callbacks.
package sound

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/loissascha/goi/internal/playback"
)

// Sound is a reusable clip. Methods are safe to call from different goroutines.
// Do not copy a Sound. Use separate Sounds for overlapping playback.
type Sound struct {
	background bool
	mu         sync.Mutex
	clip       wave
	loop       atomic.Bool
	gainControl
	stream    *Stream
	startByte int
	submitted atomic.Int64
	cancel    context.CancelFunc
	done      chan struct{}
	err       error // written by the worker, read after done closes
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

// BackgroundPlaybackSupported reports whether Android playback was packaged
// with -background-playback. Desktop outputs already run independently.
func BackgroundPlaybackSupported() bool { return playback.BackgroundEnabled() }

// SetBackgroundPlayback opts subsequent Play calls into Android's media
// service. Set this before starting a user-requested clip.
func (s *Sound) SetBackgroundPlayback(enabled bool) error {
	if enabled && !BackgroundPlaybackSupported() {
		return errors.New("sound: background playback unavailable")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.background = enabled
	return nil
}

// Duration is the length of one pass through the clip.
func (s *Sound) Duration() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return frameTime(s.clip.frames(), s.clip.rate)
}

// Position is the submitted frame cursor within the current pass, which
// can lead audible playback by the device queue. Stop freezes it; Play resets it.
func (s *Sound) Position() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return frameTime(s.PositionFrames(), s.clip.rate)
}

// PositionFrames returns the submitted cursor in sample frames. It wraps
// at loop boundaries and reaches Frames at the end of one-shot playback.
func (s *Sound) PositionFrames() int64 { return s.submitted.Load() }

func (s *Sound) submittedBlock(n, pos int) {
	if s.stream != nil {
		s.submitted.Add(int64(n / (2 * s.clip.channels)))
		return
	}
	if pos == len(s.clip.pcm) && s.loop.Load() {
		pos = 0
	}
	s.submitted.Store(int64(pos / (s.clip.channels * s.clip.bits / 8)))
}

// Frames returns the number of sample frames in a single pass.
func (s *Sound) Frames() int64   { s.mu.Lock(); defer s.mu.Unlock(); return s.clip.frames() }
func (s *Sound) SampleRate() int { s.mu.Lock(); defer s.mu.Unlock(); return s.clip.rate }
func (s *Sound) Channels() int   { s.mu.Lock(); defer s.mu.Unlock(); return s.clip.channels }

// Play starts or restarts the clip. It waits for device setup, not completion.
func (s *Sound) Play() error {
	return s.PlayFromFrame(0)
}

// PlayFromFrame restarts playback at a zero-based frame offset. Subsequent
// loops cover the whole clip. Invalid offsets leave current playback alone.
func (s *Sound) PlayFromFrame(frame int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.clip.pcm == nil {
		return errors.New("sound: closed or uninitialized")
	}
	if frame < 0 || frame >= s.clip.frames() {
		return errors.New("sound: frame outside clip")
	}
	s.stop()
	ctx, cancel := context.WithCancel(context.Background())
	s.ramp.reset(s.target.Load())
	run, err := s.open(ctx)
	if err != nil {
		cancel()
		return err
	}
	s.startByte = int(frame) * (s.clip.channels * s.clip.bits / 8)
	s.submitted.Store(frame)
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
	s.submitted.Store(0)
	return nil
}
