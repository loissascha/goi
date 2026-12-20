package camera

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"os"
	"testing"
	"time"
)

func TestInvalidSize(t *testing.T) {
	for _, s := range []image.Point{{0, 1}, {-1, 2}, {9000, 1}, {8192, 8192}} {
		if _, err := Open(Options{Width: s.X, Height: s.Y}); err == nil {
			t.Fatal(s)
		}
	}
}

func TestYUYV(t *testing.T) {
	data := []byte{16, 128, 235, 128, 99, 99, 81, 90, 81, 240}
	dst := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	got, err := decodeYUYV(dst, data, 2, 2, 6)
	if err != nil || got != dst {
		t.Fatal(err)
	}
	if got.NRGBAAt(0, 0) != (color.NRGBA{A: 255}) || got.NRGBAAt(1, 0) != (color.NRGBA{255, 255, 255, 255}) || got.NRGBAAt(0, 1) != (color.NRGBA{R: 255, A: 255}) {
		t.Fatal(got.Pix)
	}
	if _, err := decodeYUYV(nil, data[:9], 2, 2, 6); err == nil {
		t.Fatal("accepted truncated row")
	}
	if _, err := decodeYUYV(nil, data, 3, 1, 6); err == nil {
		t.Fatal("accepted odd width")
	}
}

func TestJPEG(t *testing.T) {
	var data bytes.Buffer
	src := image.NewGray(image.Rect(0, 0, 8, 8))
	for i := range src.Pix {
		src.Pix[i] = 200
	}
	if err := jpeg.Encode(&data, src, nil); err != nil {
		t.Fatal(err)
	}
	got, err := decodeJPEG(nil, data.Bytes(), 8, 8)
	if err != nil || got.NRGBAAt(0, 0) != (color.NRGBA{200, 200, 200, 255}) {
		t.Fatal(got, err)
	}
	if _, err := decodeJPEG(nil, data.Bytes(), 16, 8); err == nil {
		t.Fatal("accepted mismatched size")
	}
	if _, err := decodeJPEG(nil, data.Bytes()[:5], 8, 8); err == nil {
		t.Fatal("accepted truncated JPEG")
	}
}

func TestMJPEGOmittedTables(t *testing.T) {
	var buf bytes.Buffer
	src := image.NewRGBA(image.Rect(0, 0, 16, 16))
	if err := jpeg.Encode(&buf, src, nil); err != nil {
		t.Fatal(err)
	}
	data := bytes.Replace(buf.Bytes(), standardDHT(), nil, 1)
	if len(data) == buf.Len() {
		t.Fatal("no tables removed")
	}
	got, err := decodeJPEG(nil, data, 16, 16)
	if err != nil || got.NRGBAAt(0, 0) != (color.NRGBA{A: 255}) {
		t.Fatal(got, err)
	}
}

type blocked struct {
	entered chan struct{}
	closes  int
}

func (b *blocked) read(ctx context.Context, done <-chan struct{}, _ *image.NRGBA) (*image.NRGBA, error) {
	close(b.entered)
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-done:
		return nil, io.ErrClosedPipe
	}
}
func (b *blocked) close() { b.closes++ }

func TestClose(t *testing.T) {
	b := &blocked{entered: make(chan struct{})}
	s := &Stream{src: b, done: make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Read(ctx, nil); err != context.Canceled {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { _, err := s.Read(t.Context(), nil); result <- err }()
	<-b.entered
	s.Close()
	s.Close()
	if err := <-result; err != io.ErrClosedPipe || b.closes != 1 {
		t.Fatal(err, b.closes)
	}
	if _, err := s.Read(t.Context(), nil); err != io.ErrClosedPipe {
		t.Fatal(err)
	}
}

func TestCameraDevice(t *testing.T) {
	id := os.Getenv("GOI_TEST_CAMERA")
	if id == "" {
		t.Skip("set GOI_TEST_CAMERA to a specific camera ID to capture frames")
	}
	list, err := Devices()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range list {
		if d.ID != id {
			continue
		}
		for range 2 {
			s, err := Open(Options{DeviceID: id})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			var frame *image.NRGBA
			for range 10 {
				frame, err = s.Read(ctx, frame)
				if err != nil || frame == nil || frame.Rect.Empty() {
					t.Fatal("capture failed", err)
				}
			}
			t.Log("captured", frame.Rect.Size())
			cancel()
			s.Close()
		}
		return
	}
	t.Fatalf("camera %q not found", id)
}
