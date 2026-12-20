package camera

import (
	"context"
	"errors"
	"image"
	"io"
	"sync"
	"time"
)

// Native callbacks lend us their pixels only until return. Keep at most one
// completed frame and swap the reader's previous buffer back to the producer.
type feed struct {
	mu      sync.Mutex
	frame   *image.NRGBA
	pending bool
	ready   chan struct{}
	err     error
	stop    func()
}

func newFeed() *feed { return &feed{ready: make(chan struct{}, 1)} }

func (f *feed) publish(w, h int, fill func(*image.NRGBA)) {
	if !validSize(w, h) {
		f.fail(errors.New("camera: invalid native frame size"))
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return
	}
	f.frame = pixels(f.frame, w, h)
	fill(f.frame)
	f.pending = true
	f.notify()
}

func (f *feed) notify() {
	select {
	case f.ready <- struct{}{}:
	default:
	}
}

func (f *feed) fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err == nil {
		f.err = err
		f.frame = nil
		f.notify()
	}
}

func (f *feed) read(ctx context.Context, done <-chan struct{}, reuse *image.NRGBA) (*image.NRGBA, error) {
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-done:
			return nil, io.ErrClosedPipe
		case <-time.After(30 * time.Second):
			return nil, errors.New("camera: timed out waiting for a frame or permission")
		case <-f.ready:
		}
		f.mu.Lock()
		if err := f.err; err != nil {
			f.notify()
			f.mu.Unlock()
			return nil, err
		}
		if f.pending {
			out := f.frame
			f.frame, f.pending = reuse, false
			f.mu.Unlock()
			return out, nil
		}
		f.mu.Unlock()
	}
}

func (f *feed) close() {
	f.fail(io.ErrClosedPipe)
	f.stop()
}

// Both AVFoundation and Media Foundation can deliver opaque BGRA/BGRX.
// Negative stride denotes bottom-up storage, starting at the lowest address.
func (f *feed) bgra(data []byte, w, h, stride int) {
	pitch := max(stride, -stride)
	if !validSize(w, h) || pitch < w*4 || len(data) < w*4 || (len(data)-w*4)/pitch < h-1 {
		f.fail(errors.New("camera: invalid BGRA buffer"))
		return
	}
	f.publish(w, h, func(dst *image.NRGBA) {
		for y := 0; y < h; y++ {
			row := y
			if stride < 0 {
				row = h - 1 - y
			}
			src := data[row*pitch:][:w*4]
			out := dst.Pix[y*dst.Stride:][:w*4]
			for i := 0; i < len(src); i += 4 {
				out[i], out[i+1], out[i+2], out[i+3] = src[i+2], src[i+1], src[i], 255
			}
		}
	})
}

// Camera2 lends three YUV_420_888 planes. Chroma may be planar or interleaved;
// each view can end immediately after its final sample, without row padding.
func (f *feed) yuv420(w, h, rotation int, y, u, v []byte, ys, cs, step int) {
	fits := func(n, width, height, stride int) bool {
		return stride >= width && n >= width && (n-width)/stride >= height-1
	}
	if !validSize(w, h) || rotation < 0 || rotation >= 360 || rotation%90 != 0 ||
		step < 1 || step > 16 || !fits(len(y), w, h, ys) ||
		!fits(min(len(u), len(v)), (w-1)/2*step+1, (h+1)/2, cs) {
		f.fail(errors.New("camera: invalid YUV planes"))
		return
	}
	dw, dh := w, h
	if rotation == 90 || rotation == 270 {
		dw, dh = h, w
	}
	f.publish(dw, dh, func(dst *image.NRGBA) {
		for row := 0; row < h; row++ {
			i, inc := row*w, 1
			switch rotation {
			case 90:
				i, inc = h-1-row, h
			case 180:
				i, inc = (h-row)*w-1, -1
			case 270:
				i, inc = (w-1)*h+row, -h
			}
			for x := 0; x < w; x++ {
				c := row/2*cs + x/2*step
				cb, cr := int(u[c])-128, int(v[c])-128
				l := 298 * (int(y[row*ys+x]) - 16)
				p := dst.Pix[i*4:][:4]
				p[0], p[1], p[2], p[3] = clip(l+409*cr), clip(l-100*cb-208*cr), clip(l+516*cb), 255
				i += inc
			}
		}
	})
}
