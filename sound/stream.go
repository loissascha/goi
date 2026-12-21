package sound

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"sync"
	"sync/atomic"
)

// StreamOptions describes signed 16-bit PCM. QueueFrames limits the Go
// queue independently of hardware buffering. Zero defaults to 50 ms.
type StreamOptions struct {
	SampleRate, Channels int
	QueueFrames          int
}

// Stream keeps one output open until Close or a device failure. Use one
// producer goroutine for Write. Other methods may be called concurrently.
// Do not copy a Stream.
type Stream struct {
	*gainControl
	output      *Sound
	mu          sync.Mutex
	buf         []int16
	head, count int
	started     bool
	space, done chan struct{}
	cancel      context.CancelFunc
	err         error
	underruns   atomic.Uint64
}

func newQueue(o StreamOptions) (*Stream, error) {
	if !validFormat(o.SampleRate, o.Channels) || o.QueueFrames < 0 || o.QueueFrames > o.SampleRate*10 {
		return nil, errors.New("sound: invalid stream format or queue (maximum 10 seconds)")
	}
	if o.QueueFrames == 0 {
		o.QueueFrames = max(1, o.SampleRate/20)
	}
	s := &Sound{clip: wave{rate: o.SampleRate, channels: o.Channels, bits: 16}}
	s.SetVolume(1)
	s.ramp.reset(s.target.Load())
	q := &Stream{gainControl: &s.gainControl, output: s, buf: make([]int16, o.QueueFrames*o.Channels), space: make(chan struct{}, 1), done: make(chan struct{})}
	s.stream = q
	return q, nil
}

// NewStream waits for device setup. Call Close even if the producer stops.
func NewStream(o StreamOptions) (*Stream, error) {
	return openStream(o, false)
}

// NewBackgroundStream is NewStream with Android foreground playback enabled.
// Call Close to end the session even when the producer is idle.
func NewBackgroundStream(o StreamOptions) (*Stream, error) {
	return openStream(o, true)
}

func openStream(o StreamOptions, background bool) (*Stream, error) {
	q, err := newQueue(o)
	if err != nil {
		return nil, err
	}
	if err := q.output.SetBackgroundPlayback(background); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	q.cancel = cancel
	run, err := q.output.open(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	go func() {
		defer close(q.done)
		defer cancel()
		if err := run(); ctx.Err() == nil {
			q.err = err
		}
	}()
	return q, nil
}

// Write copies interleaved samples, waiting for space. The returned count
// is in frames, including on cancellation. No input is retained on return.
func (q *Stream) Write(ctx context.Context, samples []int16) (int, error) {
	c := q.output.clip.channels
	if len(samples)%c != 0 {
		return 0, errors.New("sound: incomplete PCM frame")
	}
	written := 0
	for len(samples) > 0 {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		q.mu.Lock()
		select {
		case <-q.done:
			q.mu.Unlock()
			if q.err != nil {
				return written, q.err
			}
			return written, io.ErrClosedPipe
		default:
		}
		tail := (q.head + q.count) % len(q.buf)
		n := copy(q.buf[tail:tail+min(len(q.buf)-tail, len(q.buf)-q.count)], samples)
		q.count += n
		if n > 0 {
			q.started = true
		}
		q.mu.Unlock()
		if n == 0 {
			select {
			case <-ctx.Done():
				return written, ctx.Err()
			case <-q.done:
			case <-q.space:
			}
		}
		written += n / c
		samples = samples[n:]
	}
	return written, nil
}

// Device requests never wait for the producer. Keep the queue lock only
// while reading the ring, without holding it during a device operation.
func (q *Stream) read(dst []byte) int {
	c := q.output.clip.channels
	q.mu.Lock()
	n := min(len(dst)/2, q.count)
	if n < len(dst)/2 && q.started {
		q.underruns.Add(1)
	}
	for j := 0; j < len(dst)/2; j += c {
		g := q.ramp.next()
		if j >= n {
			continue
		}
		for k := range c {
			v := int16(float32(q.buf[q.head+k]) * g)
			binary.LittleEndian.PutUint16(dst[2*(j+k):], uint16(v))
		}
		q.head += c
		if q.head == len(q.buf) {
			q.head = 0
		}
	}
	q.count -= n
	q.mu.Unlock()
	clear(dst[n*2:])
	if n > 0 {
		select {
		case q.space <- struct{}{}:
		default:
		}
	}
	return len(dst)
}

// QueuedFrames excludes frames already submitted to the backend.
func (q *Stream) QueuedFrames() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.count / q.output.clip.channels
}

// SubmittedFrames includes silence and may lead audible playback.
func (q *Stream) SubmittedFrames() int64 { return q.output.submitted.Load() }

// Underruns counts short device requests after the first write.
func (q *Stream) Underruns() uint64     { return q.underruns.Load() }
func (q *Stream) Done() <-chan struct{} { return q.done }
func (q *Stream) Err() error {
	select {
	case <-q.done:
		return q.err
	default:
		return nil
	}
}

// Close discards queued samples, releases the device and unblocks Write.
func (q *Stream) Close() error {
	q.cancel()
	<-q.done
	q.mu.Lock()
	q.buf = nil
	q.count = 0
	q.mu.Unlock()
	return q.err
}
