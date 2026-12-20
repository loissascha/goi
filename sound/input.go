package sound

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
)

// ErrInputUnsupported indicates that this platform has no capture adapter.
var ErrInputUnsupported = errors.New("sound: audio input unsupported on this platform")

// InputDevice describes a capture source. ID is opaque and may change after
// reconnecting. Monitor indicates a playback monitor rather than a microphone.
type InputDevice struct {
	ID, Name string
	Monitor  bool
}

// InputDevices lists available sources without starting capture. It may block;
// call from a worker, especially in browsers where enumeration is asynchronous.
func InputDevices() ([]InputDevice, error) { return inputDevices() }

// InputOptions selects signed 16-bit mono or interleaved stereo capture.
// An empty DeviceID uses the system default. QueueFrames defaults to 50 ms.
type InputOptions struct {
	DeviceID             string
	SampleRate, Channels int
	QueueFrames          int
}

// Input captures into a bounded queue. Use one reader; Close and DroppedFrames
// may be called concurrently. Do not copy an Input.
type Input struct {
	mu          sync.Mutex
	channels    int
	buf         []int16
	head, count int
	dropped     uint64
	ready       chan struct{}
	err         error
	stop        func()
	once        sync.Once
}

// NewInput requests capture. Call from a user action in browsers. Permission
// or device errors can also arrive through Read. Always Close the returned input.
func NewInput(o InputOptions) (*Input, error) {
	in, err := newInputQueue(o)
	if err != nil {
		return nil, err
	}
	stop, err := in.openInput(o)
	if err != nil {
		return nil, err
	}
	in.stop = stop
	return in, nil
}

// Keep native buffers alive until the worker has released the device.
func (in *Input) runCapture(run func(<-chan struct{}) error) func() {
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		if err := run(stop); err != nil {
			in.finish(err)
		}
	}()
	return func() { close(stop); <-done }
}

func newInputQueue(o InputOptions) (*Input, error) {
	if !validFormat(o.SampleRate, o.Channels) || o.QueueFrames < 0 || o.QueueFrames > o.SampleRate*10 || strings.IndexByte(o.DeviceID, 0) >= 0 {
		return nil, errors.New("sound: invalid input device, format or queue (maximum 10 seconds)")
	}
	if o.QueueFrames == 0 {
		o.QueueFrames = max(1, o.SampleRate/20)
	}
	return &Input{channels: o.Channels, buf: make([]int16, o.QueueFrames*o.Channels), ready: make(chan struct{}, 1)}, nil
}

// Keep recent audio even when a reader falls behind. Never wait for space
// on the device callback thread.
func (in *Input) push(samples []int16) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.err != nil || len(samples) == 0 {
		return
	}
	size := len(in.buf)
	if excess := in.count + len(samples) - size; excess > 0 {
		in.dropped += uint64(excess / in.channels)
		discard := min(excess, in.count)
		in.head = (in.head + discard) % size
		in.count -= discard
		samples = samples[excess-discard:]
	}
	tail := (in.head + in.count) % size
	n := copy(in.buf[tail:], samples)
	copy(in.buf, samples[n:])
	in.count += len(samples)
	select {
	case in.ready <- struct{}{}:
	default:
	}
}

// Read waits for at least one frame, then copies up to len(dst)/Channels
// frames. The count is in frames. Canceling ctx ends only this read.
func (in *Input) Read(ctx context.Context, dst []int16) (int, error) {
	if len(dst)%in.channels != 0 {
		return 0, errors.New("sound: incomplete PCM frame")
	}
	if len(dst) == 0 {
		return 0, nil
	}
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		in.mu.Lock()
		if in.err != nil {
			err := in.err
			in.mu.Unlock()
			return 0, err
		}
		if in.count > 0 {
			n := min(in.count, len(dst))
			first := copy(dst[:n], in.buf[in.head:])
			copy(dst[first:n], in.buf)
			in.head = (in.head + n) % len(in.buf)
			in.count -= n
			in.mu.Unlock()
			return n / in.channels, nil
		}
		in.mu.Unlock()
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-in.ready:
		}
	}
}

// DroppedFrames counts frames discarded by the Go queue, excluding device losses.
func (in *Input) DroppedFrames() uint64 {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.dropped
}

func (in *Input) finish(err error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.err == nil {
		in.err = err
		in.buf = nil
		close(in.ready)
	}
}

// Close stops capture, discards unread frames and wakes a blocked Read with
// io.ErrClosedPipe unless capture already failed. Repeated calls are safe.
func (in *Input) Close() {
	in.once.Do(func() {
		in.finish(io.ErrClosedPipe)
		if in.stop != nil {
			in.stop()
		}
	})
}
