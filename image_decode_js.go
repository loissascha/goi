//go:build wasm

package goi

import (
	_ "embed"
	"image"
	"sync"
	"syscall/js"
	"time"
)

//go:embed image_decode_worker.js
var imageWorkerSource string

// One worker per WASM instance. Serializing transfers limits the number of
// large canvases and pixel buffers in flight even when many requests finish.
var decoder struct {
	sync.Mutex
	worker   js.Value
	disabled bool
}

func browserImage(data []byte, cfg image.Config) *image.NRGBA {
	decoder.Lock()
	defer decoder.Unlock()
	if decoder.disabled {
		return nil
	}
	// Worker creation can throw synchronously under a strict CSP. Other
	// browsers report the same failure with an asynchronous error event.
	defer func() {
		if v := recover(); v != nil {
			if _, ok := v.(js.Error); !ok {
				panic(v)
			}
			disableDecoder()
		}
	}()
	g := js.Global()
	if !decoder.worker.Truthy() {
		if !g.Get("Worker").Truthy() || !g.Get("OffscreenCanvas").Truthy() || !g.Get("createImageBitmap").Truthy() {
			decoder.disabled = true
			return nil
		}
		blob := g.Get("Blob").New([]any{imageWorkerSource}, map[string]any{"type": "text/javascript"})
		url := g.Get("URL").Call("createObjectURL", blob)
		defer g.Get("URL").Call("revokeObjectURL", url)
		decoder.worker = g.Get("Worker").New(url)
	}
	w := decoder.worker
	done := make(chan js.Value, 1)
	reply := js.FuncOf(func(_ js.Value, args []js.Value) any {
		e := args[0]
		if e.Get("type").String() == "error" {
			e.Call("preventDefault")
		}
		select {
		case done <- e.Get("data"):
		default:
		}
		return nil
	})
	defer reply.Release()
	for _, name := range []string{"onmessage", "onerror", "onmessageerror"} {
		w.Set(name, reply)
		defer w.Set(name, js.Null())
	}
	input := g.Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(input, data)
	w.Call("postMessage", map[string]any{"bytes": input, "width": cfg.Width, "height": cfg.Height}, []any{input.Get("buffer")})
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	select {
	case pixels := <-done:
		if pixels.IsUndefined() {
			disableDecoder()
			return nil
		}
		if pixels.IsNull() || pixels.Length() != 4*cfg.Width*cfg.Height {
			return nil
		}
		dst := image.NewNRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
		js.CopyBytesToGo(dst.Pix, pixels)
		return dst
	case <-timer.C:
		disableDecoder()
		return nil
	}
}

func disableDecoder() {
	decoder.disabled = true
	if decoder.worker.Truthy() {
		decoder.worker.Call("terminate")
		decoder.worker = js.Undefined()
	}
}
