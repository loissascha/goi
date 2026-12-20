package camera

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"syscall/js"
	"time"

	"github.com/loissascha/goi/internal/webmedia"
)

func browserError(err *error) {
	if r := recover(); r != nil {
		if e, ok := r.(js.Error); ok {
			*err = fmt.Errorf("camera: %s", e)
			return
		}
		panic(r)
	}
}

func devices() (list []Device, err error) {
	defer browserError(&err)
	md, err := webmedia.Devices()
	if err != nil {
		return nil, err
	}
	if !md.Get("enumerateDevices").Truthy() {
		return nil, ErrUnsupported
	}
	items, err := webmedia.Await(md.Call("enumerateDevices"))
	if err != nil {
		return nil, err
	}
	for i := 0; i < items.Length(); i++ {
		item := items.Index(i)
		if item.Get("kind").String() == "videoinput" && item.Get("deviceId").String() != "" {
			list = append(list, Device{ID: item.Get("deviceId").String(), Name: item.Get("label").String()})
		}
	}
	return list, nil
}

type browser struct {
	video, canvas, ctx, stream, track js.Value
	ready                             chan struct{}
	err                               error
	closed                            bool
	frame                             js.Func
	request                           int
	next                              chan struct{}
}

func open(o Options) (src source, err error) {
	defer browserError(&err)
	md, err := webmedia.Devices()
	if err != nil {
		return nil, err
	}
	doc := js.Global().Get("document")
	if !doc.Truthy() || !md.Get("getUserMedia").Truthy() {
		return nil, ErrUnsupported
	}
	b := &browser{video: doc.Call("createElement", "video"), canvas: doc.Call("createElement", "canvas"), ready: make(chan struct{}), next: make(chan struct{}, 1)}
	if !b.video.Get("requestVideoFrameCallback").Truthy() {
		return nil, errors.New("camera: video frame callbacks unavailable")
	}
	b.video.Set("muted", true)
	b.video.Set("playsInline", true)
	b.ctx = b.canvas.Call("getContext", "2d", map[string]any{"willReadFrequently": true})
	if !b.ctx.Truthy() {
		return nil, errors.New("camera: 2D canvas unavailable")
	}
	video := map[string]any{"width": o.Width, "height": o.Height}
	if o.DeviceID != "" {
		video["deviceId"] = map[string]any{"exact": o.DeviceID}
	}
	promise := md.Call("getUserMedia", map[string]any{"video": video, "audio": false})
	go func() {
		defer close(b.ready)
		b.err = b.connect(promise)
		if b.err != nil {
			b.close()
		}
	}()
	return b, nil
}

func (b *browser) connect(p js.Value) (err error) {
	defer browserError(&err)
	stream, err := webmedia.Await(p)
	if err != nil {
		return fmt.Errorf("camera: %w", err)
	}
	if b.closed {
		webmedia.Stop(stream)
		return io.ErrClosedPipe
	}
	b.stream = stream
	b.track = stream.Call("getVideoTracks").Index(0)
	b.video.Set("srcObject", stream)
	b.frame = js.FuncOf(func(js.Value, []js.Value) any {
		select {
		case b.next <- struct{}{}:
		default:
		}
		b.request = b.video.Call("requestVideoFrameCallback", b.frame).Int()
		return nil
	})
	b.request = b.video.Call("requestVideoFrameCallback", b.frame).Int()
	_, err = webmedia.Await(b.video.Call("play"))
	return err
}

func (b *browser) close() {
	if b.closed {
		return
	}
	b.closed = true
	if b.frame.Value.Truthy() {
		b.video.Call("cancelVideoFrameCallback", b.request)
		b.frame.Release()
	}
	if b.stream.Truthy() {
		webmedia.Stop(b.stream)
		b.video.Set("srcObject", js.Null())
	}
}

func (b *browser) read(ctx context.Context, done <-chan struct{}, dst *image.NRGBA) (frame *image.NRGBA, err error) {
	defer browserError(&err)
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-done:
		return nil, io.ErrClosedPipe
	case <-b.ready:
		if b.err != nil {
			return nil, b.err
		}
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-done:
		return nil, io.ErrClosedPipe
	case <-time.After(5 * time.Second):
		return nil, errors.New("camera: browser video stalled")
	case <-b.next:
	}
	if b.track.Get("readyState").String() == "ended" {
		return nil, errors.New("camera: device disconnected")
	}
	w, h := b.video.Get("videoWidth").Int(), b.video.Get("videoHeight").Int()
	if !validSize(w, h) {
		return nil, errors.New("camera: unsupported browser video size")
	}
	if b.canvas.Get("width").Int() != w || b.canvas.Get("height").Int() != h {
		b.canvas.Set("width", w)
		b.canvas.Set("height", h)
	}
	b.ctx.Call("drawImage", b.video, 0, 0)
	data := b.ctx.Call("getImageData", 0, 0, w, h).Get("data")
	dst = pixels(dst, w, h)
	js.CopyBytesToGo(dst.Pix, data)
	return dst, nil
}
