package video

import (
	"context"
	"errors"
	"image"
	"os"
	"time"
)

// Frame is a caller-owned still and its actual presentation time.
type Frame struct {
	Image     *image.NRGBA
	Position  time.Duration // relative to the first video sample
	Timestamp time.Duration // native sample timestamp, including stream offset
}

// FrameAt decodes a still independently of playback. A zero size requests
// full resolution; otherwise the picture fits inside size without enlargement.
// Call on a worker and cancel obsolete scrub requests. A native read already
// in progress can finish before cancellation takes effect. Only local files
// and staged clips on Linux and Win32 amd64 are supported. Other sources and backends
// return ErrUnsupported. Time is relative to the first video sample. The
// result is the first frame at or after at (within 1 µs of rounding), or
// io.EOF if no such frame exists.
func (p *Player) FrameAt(ctx context.Context, at time.Duration, size image.Point) (Frame, error) {
	if at < 0 || size != (image.Point{}) && (size.X < 1 || size.Y < 1) {
		return Frame{}, errors.New("video: invalid frame time or bounds")
	}
	p.mu.Lock()
	if p.id == 0 {
		p.mu.Unlock()
		return Frame{}, os.ErrClosed
	}
	if p.frameReader == nil {
		p.frameReader = make(chan struct{}, 1)
	}
	gate := p.frameReader
	p.mu.Unlock()
	select {
	case <-ctx.Done():
		return Frame{}, ctx.Err()
	case gate <- struct{}{}:
	}
	defer func() { <-gate }()
	if err := ctx.Err(); err != nil {
		return Frame{}, err
	}
	p.mu.Lock()
	source, closed := p.source, p.id == 0
	p.mu.Unlock()
	if closed {
		return Frame{}, os.ErrClosed
	}
	return decodeFrame(ctx, source, at, size)
}
