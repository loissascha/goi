//go:build !sdl3 && !gogpu

// Package web hosts one Goi window in a browser canvas.
package web

import (
	"fmt"
	"image"
	"math"
	"syscall/js"
	"time"

	"github.com/loissascha/goi/internal/backend"
)

type Window struct {
	backend.Config
	Wake          <-chan struct{}
	OnDemand      bool
	FrameInterval time.Duration

	canvas, editor, ctx, pixels js.Value
	width, height               int
	logicalHeight               float32
	events                      chan struct{}
	cleanup                     []func()
	composing                   bool
}

func (w *Window) invalidate() {
	select {
	case w.events <- struct{}{}:
	default:
	}
}

func (w *Window) listen(target js.Value, name string, handle func(js.Value)) {
	f := js.FuncOf(func(_ js.Value, args []js.Value) any {
		handle(args[0])
		w.invalidate()
		return nil
	})
	target.Call("addEventListener", name, f)
	w.cleanup = append(w.cleanup, func() {
		target.Call("removeEventListener", name, f)
		f.Release()
	})
}

func (w *Window) Run(draw func(int, int, float32) (*image.RGBA, image.Rectangle, bool, error)) error {
	g := js.Global()
	doc := g.Get("document")
	if !doc.Truthy() || !doc.Get("body").Truthy() {
		return fmt.Errorf("goiweb: start after the document body is available")
	}
	w.events = make(chan struct{}, 1)
	w.canvas = doc.Call("querySelector", "canvas#goi")
	if !w.canvas.Truthy() {
		w.canvas = doc.Call("createElement", "canvas")
		w.canvas.Set("id", "goi")
		w.canvas.Get("style").Set("cssText", fmt.Sprintf("display:block;width:%dpx;height:%dpx", w.Width, w.Height))
		doc.Get("body").Call("appendChild", w.canvas)
	}
	w.ctx = w.canvas.Call("getContext", "2d")
	if !w.ctx.Truthy() {
		return fmt.Errorf("goiweb: Canvas 2D unavailable")
	}
	defer func() {
		for i := len(w.cleanup) - 1; i >= 0; i-- {
			w.cleanup[i]()
		}
	}()
	w.canvas.Set("tabIndex", 0)
	w.canvas.Get("style").Set("touchAction", "none")
	title := func(s string) error { doc.Set("title", s); return nil }
	title(w.Title)
	noop := func() error { return nil }
	w.Open(backend.Driver{Title: title, Minimize: noop, Maximize: noop, Restore: noop,
		Fullscreen: func(bool) error { return nil }}, copyText)
	w.bindInput(doc)
	w.listen(g, "resize", func(js.Value) {})
	if ro := g.Get("ResizeObserver"); ro.Truthy() {
		resize := js.FuncOf(func(js.Value, []js.Value) any { w.invalidate(); return nil })
		observer := ro.New(resize)
		observer.Call("observe", w.canvas)
		defer resize.Release()
		defer observer.Call("disconnect")
	}

	// Only the Run goroutine draws. Browser callbacks return immediately;
	// multiple input events can accumulate before the next animation frame.
	ticks := make(chan struct{}, 1)
	frame := js.FuncOf(func(js.Value, []js.Value) any { ticks <- struct{}{}; return nil })
	defer frame.Release()
	var next time.Time
	for {
		g.Call("requestAnimationFrame", frame)
		<-ticks
		if w.Dispatch() {
			return nil
		}
		now := time.Now()
		if now.Before(next) {
			continue
		}
		next = now.Add(w.FrameInterval)
		select {
		case <-w.events:
		default:
		}
		rect := w.canvas.Call("getBoundingClientRect")
		dpr := g.Get("devicePixelRatio").Float()
		width := math.Round(rect.Get("width").Float() * dpr)
		height := math.Round(rect.Get("height").Float() * dpr)
		if width > 16384 || height > 16384 || width*height > 32<<20 {
			return fmt.Errorf("goiweb: canvas too large: %.0f×%.0f", width, height)
		}
		if width > 0 && height > 0 {
			scale := float32(dpr) * w.Scale
			w.logicalHeight = float32(height) / scale
			img, damage, closed, err := draw(int(width), int(height), scale)
			if closed || err != nil {
				return err
			}
			w.present(img, damage)
			w.updateCursor()
			w.syncEditor(doc, rect)
		}
		if w.OnDemand || width == 0 || height == 0 {
			select {
			case <-w.events:
			case <-w.Wake:
			}
		}
	}
}

func (w *Window) present(img *image.RGBA, damage image.Rectangle) {
	width, height := img.Rect.Dx(), img.Rect.Dy()
	if width != w.width || height != w.height {
		w.width, w.height = width, height
		w.canvas.Set("width", width)
		w.canvas.Set("height", height)
		w.pixels = w.ctx.Call("createImageData", width, height)
		damage = img.Rect
	}
	if damage.Empty() {
		return
	}
	// Copy a contiguous band in one crossing, then paint only the dirty box.
	data := w.pixels.Get("data")
	start, end := damage.Min.Y*img.Stride, damage.Max.Y*img.Stride
	js.CopyBytesToJS(data.Call("subarray", start, end), img.Pix[start:end])
	w.ctx.Call("putImageData", w.pixels, 0, 0, damage.Min.X, damage.Min.Y, damage.Dx(), damage.Dy())
}
