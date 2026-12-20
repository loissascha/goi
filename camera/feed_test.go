package camera

import (
	"context"
	"errors"
	"image"
	"image/color"
	"io"
	"testing"
)

func TestNativeFeed(t *testing.T) {
	f := newFeed()
	closed := 0
	f.stop = func() { closed++ }
	s := &Stream{src: f, done: make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Read(ctx, nil); err != context.Canceled {
		t.Fatal(err)
	}
	f.bgra([]byte{0, 0, 0, 0}, 1, 1, 4)
	// Bottom-up with padding. The newest image replaces the pending one.
	data := []byte{3, 2, 1, 0, 99, 99, 6, 5, 4, 0}
	f.bgra(data, 1, 2, -6)
	clear(data)
	reuse := image.NewNRGBA(image.Rect(0, 0, 1, 2))
	got, err := s.Read(t.Context(), reuse)
	if err != nil || got.NRGBAAt(0, 0) != (color.NRGBA{4, 5, 6, 255}) || got.NRGBAAt(0, 1) != (color.NRGBA{1, 2, 3, 255}) {
		t.Fatal(got, err)
	}
	f.bgra(data, 1, 2, 6)
	next, err := s.Read(t.Context(), nil)
	if err != nil || next != reuse || got.Pix[0] != 4 {
		t.Fatal("unexpected buffer ownership", err)
	}
	s.Close()
	s.Close()
	f.bgra(data, 1, 2, 6)
	if _, err := s.Read(t.Context(), nil); err != io.ErrClosedPipe || closed != 1 {
		t.Fatal(err, closed)
	}
}

func TestCamera2Rotation(t *testing.T) {
	// Padded Y rows, neutral interleaved chroma. The top-left pixel is white.
	for _, tt := range []struct{ angle, w, h, x, y int }{
		{0, 4, 2, 0, 0}, {90, 2, 4, 1, 0}, {180, 4, 2, 3, 1}, {270, 2, 4, 0, 3},
	} {
		f := newFeed()
		c := []byte{128, 0, 128}
		f.yuv420(4, 2, tt.angle, []byte{235, 16, 16, 16, 77, 16, 16, 16, 16}, c, c, 5, 4, 2)
		frame, err := f.read(t.Context(), nil, nil)
		if err != nil || frame.Rect.Size() != image.Pt(tt.w, tt.h) || frame.NRGBAAt(tt.x, tt.y) != (color.NRGBA{255, 255, 255, 255}) {
			t.Fatal(tt, frame, err)
		}
	}
	f := newFeed()
	f.yuv420(2, 2, 0, []byte{81, 81, 81, 81}, []byte{90}, []byte{240}, 2, 1, 1)
	frame, err := f.read(t.Context(), nil, nil)
	if err != nil || frame.NRGBAAt(1, 1) != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatal(frame, err)
	}
}

func TestNativeFailures(t *testing.T) {
	f := newFeed()
	f.yuv420(2, 2, 90, []byte{16, 16}, nil, nil, 2, 1, 1)
	if _, err := f.read(t.Context(), nil, nil); err == nil {
		t.Fatal("truncated plane")
	}
	f = newFeed()
	f.bgra([]byte{0, 0, 0}, 1, 1, 4)
	if _, err := f.read(t.Context(), nil, nil); err == nil {
		t.Fatal("truncated BGRA")
	}
	f = newFeed()
	lost := errors.New("lost device")
	f.fail(lost)
	f.fail(io.ErrClosedPipe)
	for range 2 {
		if _, err := f.read(t.Context(), nil, nil); err != lost {
			t.Fatal(err)
		}
	}
}
