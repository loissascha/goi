// Package camera captures webcam frames independently of Goi windows.
package camera

import (
	"context"
	"errors"
	"image"
	"io"
	"sync"
)

var (
	ErrUnsupported = errors.New("camera: unsupported platform")
	ErrNoDevice    = errors.New("camera: no compatible camera found")
)

// Device identifies a video input. IDs are opaque and can change on reconnect.
// Sizes lists known discrete resolutions. It may be empty, especially on web.
type Device struct {
	ID, Name string
	Sizes    []image.Point
}

// Devices lists inputs without starting capture. Call on a worker; browsers
// resolve device discovery asynchronously and may hide IDs before permission.
func Devices() ([]Device, error) { return devices() }

// Options requests a camera and resolution. Empty DeviceID selects the default.
// Zero dimensions request 640x480. Drivers may negotiate a different size.
type Options struct {
	DeviceID      string
	Width, Height int
}

type source interface {
	read(context.Context, <-chan struct{}, *image.NRGBA) (*image.NRGBA, error)
	close()
}

// Stream is a single-reader capture session. Do not copy it.
type Stream struct {
	src  source
	mu   sync.Mutex
	done chan struct{}
	once sync.Once
}

func validSize(w, h int) bool {
	return w > 0 && h > 0 && w <= 8192 && h <= 8192 && w*h <= 4096*4096
}

// Open requests capture. In browsers call from a user action. Permission and
// setup errors may arrive through Read. Always close a successfully opened stream.
func Open(o Options) (*Stream, error) {
	if o.Width == 0 && o.Height == 0 {
		o.Width, o.Height = 640, 480
	}
	if !validSize(o.Width, o.Height) {
		return nil, errors.New("camera: invalid resolution")
	}
	src, err := open(o)
	if err != nil {
		return nil, err
	}
	return &Stream{src: src, done: make(chan struct{})}, nil
}

// Read waits for the next frame and returns caller-owned, zero-origin pixels.
// Pass nil to allocate, or transfer a previous frame back to the stream for
// reuse. After passing it in, only use the returned frame. Never recycle a
// frame still being displayed. Cancellation ends this read only.
func (s *Stream) Read(ctx context.Context, reuse *image.NRGBA) (*image.NRGBA, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.done:
		return nil, io.ErrClosedPipe
	default:
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.src.read(ctx, s.done, reuse)
}

// Close interrupts Read, stops capture and releases device resources.
// It is safe to call concurrently and more than once.
func (s *Stream) Close() {
	s.once.Do(func() {
		close(s.done)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.src.close()
	})
}

func pixels(dst *image.NRGBA, w, h int) *image.NRGBA {
	r := image.Rect(0, 0, w, h)
	if dst != nil && dst.Rect == r && dst.Stride == 4*w && len(dst.Pix) >= 4*w*h {
		return dst
	}
	return image.NewNRGBA(r)
}
