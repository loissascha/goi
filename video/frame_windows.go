//go:build amd64 && !gogpu && !sdl3

package video

import (
	"context"
	"errors"
	"image"
	"io"
	"math"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/loissascha/goi/internal/mfvideo"
	"golang.org/x/sys/windows"
)

var (
	openReader   = windows.NewLazySystemDLL("mfreadwrite.dll").NewProc("MFCreateSourceReaderFromURL")
	newType      = mf.NewProc("MFCreateMediaType")
	processVideo = guid("fb394f3d-ccf1-42ee-bbb3-f9b845d5681d")
	majorType    = guid("48eba18e-f8c9-4687-bf11-0a74c9f96a8f")
	videoType    = guid("73646976-0000-0010-8000-00aa00389b71")
	subtype      = guid("f7e34c9a-42e8-4714-b74b-cb29d72c35e5")
	rgb32        = guid("00000016-0000-0010-8000-00aa00389b71")
	frameSize    = guid("1652c33d-d6b2-4012-b834-72030849a37d")
	rowStride    = guid("644b4e48-1e02-4516-b0eb-c01ca9d49ac6")
)

const firstVideo = 0xfffffffc

func decodeFrame(ctx context.Context, source string, at time.Duration, size image.Point) (frame Frame, err error) {
	if !filepath.IsAbs(source) {
		return Frame{}, ErrUnsupported
	}
	// Keep the caller's COM apartment and the playback clock untouched.
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		frame, err = readFrame(ctx, source, at, size)
	}()
	<-done
	if ctx.Err() != nil {
		return Frame{}, ctx.Err()
	}
	return
}

func readFrame(ctx context.Context, source string, at time.Duration, size image.Point) (Frame, error) {
	for _, proc := range []*windows.LazyProc{startup, shutdown, attributes, newType, openReader} {
		if err := proc.Find(); err != nil {
			return Frame{}, err
		}
	}
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil && err != syscall.Errno(1) {
		return Frame{}, err
	}
	defer windows.CoUninitialize()
	hr, _, _ := startup.Call(0x20070, 0)
	if err := check("MFStartup", hr); err != nil {
		return Frame{}, err
	}
	defer shutdown.Call()
	var a, reader, typ *object
	hr, _, _ = attributes.Call(uintptr(unsafe.Pointer(&a)), 1)
	if err := check("frame attributes", hr); err != nil {
		return Frame{}, err
	}
	defer a.release()
	if err := check("enable RGB conversion", a.call(21, uintptr(unsafe.Pointer(&processVideo)), 1)); err != nil {
		return Frame{}, err
	}
	path, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return Frame{}, err
	}
	hr, _, _ = openReader.Call(uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(&reader)))
	if err := check("open frame reader", hr); err != nil {
		return Frame{}, err
	}
	defer reader.release()
	if err := check("disable streams", reader.call(4, 0xfffffffe, 0)); err != nil {
		return Frame{}, err
	}
	if err := check("select video", reader.call(4, firstVideo, 1)); err != nil {
		return Frame{}, err
	}
	hr, _, _ = newType.Call(uintptr(unsafe.Pointer(&typ)))
	if err := check("frame type", hr); err != nil {
		return Frame{}, err
	}
	defer typ.release()
	if err := check("video type", typ.call(24, uintptr(unsafe.Pointer(&majorType)), uintptr(unsafe.Pointer(&videoType)))); err != nil {
		return Frame{}, err
	}
	if err := check("RGB32", typ.call(24, uintptr(unsafe.Pointer(&subtype)), uintptr(unsafe.Pointer(&rgb32)))); err != nil {
		return Frame{}, err
	}
	if err := check("select RGB32", reader.call(7, firstVideo, 0, uintptr(unsafe.Pointer(typ)))); err != nil {
		return Frame{}, err
	}
	// B-frame reordering and container edits can shift the first sample.
	// Measure this reader's origin before seeking, preserving raw PTS too.
	var origin time.Duration
	first := true
	for {
		if err := ctx.Err(); err != nil {
			return Frame{}, err
		}
		var sample *object
		var flags uint32
		var ticks int64
		hr = reader.call(9, firstVideo, 0, 0, uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&ticks)), uintptr(unsafe.Pointer(&sample)))
		if err := check("read frame", hr); err != nil {
			return Frame{}, err
		}
		if flags&1 != 0 {
			sample.release()
			return Frame{}, errors.New("video: frame reader failed")
		}
		if sample != nil && ticks >= math.MinInt64/100 && ticks <= math.MaxInt64/100 {
			pts := time.Duration(ticks) * 100
			if first {
				first = false
				origin = pts
				if at > time.Second {
					sample.release()
					var format windows.GUID
					// VT_I8, in 100 ns units. Seek before the target and
					// decode forward; never infer a frame index from fps.
					pos := [3]int64{20, int64((at - time.Second) / 100), 0}
					hr = reader.call(8, uintptr(unsafe.Pointer(&format)), uintptr(unsafe.Pointer(&pos)))
					if uint32(hr) == 0xc00d36e5 {
						return Frame{}, io.EOF
					} // MF_E_INVALID_POSITION
					if err := check("seek frame", hr); err != nil {
						return Frame{}, err
					}
					continue
				}
			}
			if pts-origin >= at-time.Microsecond {
				defer sample.release()
				img, err := copyFrame(ctx, reader, sample, size)
				if err != nil {
					return Frame{}, err
				}
				return Frame{Image: img, Position: pts - origin, Timestamp: pts}, nil
			}
		}
		sample.release()
		if flags&2 != 0 {
			return Frame{}, io.EOF
		}
	}
}

func copyFrame(ctx context.Context, reader, sample *object, size image.Point) (*image.NRGBA, error) {
	var typ, buf *object
	if err := check("current frame type", reader.call(6, firstVideo, uintptr(unsafe.Pointer(&typ)))); err != nil {
		return nil, err
	}
	defer typ.release()
	var format windows.GUID
	if int32(typ.call(10, uintptr(unsafe.Pointer(&subtype)), uintptr(unsafe.Pointer(&format)))) < 0 || format != rgb32 {
		return nil, errors.New("video: expected RGB32")
	}
	var dims uint64
	if err := check("frame size", typ.call(8, uintptr(unsafe.Pointer(&frameSize)), uintptr(unsafe.Pointer(&dims)))); err != nil {
		return nil, err
	}
	w, h := int(dims>>32), int(uint32(dims))
	if w < 1 || h < 1 || w > 16384 || h > 16384 || w*h > 1<<26 {
		return nil, errors.New("video: invalid frame dimensions")
	}
	var stride int32
	if int32(typ.call(7, uintptr(unsafe.Pointer(&rowStride)), uintptr(unsafe.Pointer(&stride)))) < 0 || stride == 0 {
		stride = int32(-w * 4)
	}
	w, h, offset, err := mfvideo.Visible(unsafe.Pointer(typ), w, h, int(stride))
	if err != nil {
		return nil, err
	}
	if err := check("frame buffer", sample.call(41, uintptr(unsafe.Pointer(&buf)))); err != nil {
		return nil, err
	}
	defer buf.release()
	var data *byte
	var n uint32
	if err := check("lock frame", buf.call(3, uintptr(unsafe.Pointer(&data)), 0, uintptr(unsafe.Pointer(&n)))); err != nil {
		return nil, err
	}
	defer buf.call(4)
	pitch := max(int(stride), -int(stride))
	if data == nil || pitch < w*4 || int(n) < offset+(h-1)*pitch+w*4 {
		return nil, errors.New("video: truncated frame")
	}
	src := unsafe.Slice(data, n)[offset:]
	dw, dh := w, h
	if size.X > 0 {
		fit := min(1.0, float64(size.X)/float64(w), float64(size.Y)/float64(h))
		dw, dh = max(1, int(math.Round(float64(w)*fit))), max(1, int(math.Round(float64(h)*fit)))
	}
	img := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row := (2*y + 1) * h / (2 * dh)
		if stride < 0 {
			row = h - 1 - row
		}
		line := src[row*pitch:][:w*4]
		out := img.Pix[y*img.Stride:]
		for x := range dw {
			i := 4 * ((2*x + 1) * w / (2 * dw))
			j := 4 * x
			out[j], out[j+1], out[j+2], out[j+3] = line[i+2], line[i+1], line[i], 255
		}
	}
	return img, nil
}
