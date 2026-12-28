//go:build !sdl3

// Package web hosts one Goi window in a browser canvas.
package web

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"syscall/js"
	"time"

	"github.com/loissascha/goi/desktop"
	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/software"
	"github.com/loissascha/goi/internal/render/webgl"
)

type Window struct {
	backend.Config
	Wake                <-chan struct{}
	OnDemand            bool
	FrameInterval       time.Duration
	OnDrop              func([]desktop.Document)
	drops               [][]desktop.Document
	fullscreen, focused bool
	touch               backend.Touch

	canvas, editor, ctx, pixels js.Value
	straight                    *image.NRGBA
	width, height               int
	logicalHeight               float32
	events                      chan struct{}
	cleanup                     []func()
	composing                   bool
	video                       videoSurface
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

func (w *Window) initTouch() {
	w.touch.Base = w.Scale
	w.PinchZoom = true
}

func (w *Window) Run(display *render.Frame, draw func(int, int, float32) (bool, error)) error {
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
	defer func() {
		for i := len(w.cleanup) - 1; i >= 0; i-- {
			w.cleanup[i]()
		}
	}()
	var gpu webgl.Device
	if (w.Renderer == "" || w.Renderer == "auto") && w.canvas.Get("dataset").Get("renderer").String() != "software" {
		w.Renderer = "webgl2"
	}
	var history render.History
	var lost, restore bool
	if w.Renderer == "webgl2" {
		w.ctx = w.canvas.Call("getContext", "webgl2", map[string]any{"alpha": true, "antialias": false, "preserveDrawingBuffer": true})
		if w.ctx.Truthy() {
			display.LinearImages = true
			display.AtlasRegions = make([]image.Rectangle, 0, 16)
			defer gpu.Close()
			if err := gpu.Init(w.ctx); err != nil {
				return err
			}
			display.MaxTexture = gpu.MaxTexture()
			w.listen(w.canvas, "webglcontextlost", func(e js.Value) { e.Call("preventDefault"); lost = true })
			w.listen(w.canvas, "webglcontextrestored", func(js.Value) { lost = false; restore = true })
		}
	}
	if !w.ctx.Truthy() {
		w.Renderer = "software"
		w.ctx = w.canvas.Call("getContext", "2d")
		if !w.ctx.Truthy() {
			return fmt.Errorf("goiweb: Canvas 2D unavailable")
		}
	}
	w.canvas.Get("dataset").Set("activeRenderer", w.Renderer)
	w.canvas.Set("tabIndex", 0)
	w.canvas.Get("style").Set("touchAction", "none")
	title := func(s string) error { doc.Set("title", s); return nil }
	title(w.Title)
	noop := func() error { return nil }
	w.bindServices(doc)
	w.Open(backend.Driver{Title: title, Minimize: noop, Maximize: noop, Restore: noop,
		Fullscreen: w.setFullscreen}, w.copyText)
	w.bindInput(doc)
	defer w.video.close()
	w.listen(doc, "visibilitychange", func(js.Value) {
		if doc.Get("hidden").Bool() {
			w.video.close()
		}
	})
	w.listen(g, "pagehide", func(js.Value) { w.video.close() })
	w.initTouch()
	if media := g.Get("matchMedia"); media.Truthy() {
		w.touch.Reduced = g.Call("matchMedia", "(prefers-reduced-motion: reduce)").Get("matches").Bool()
	}
	if viewport := g.Get("visualViewport"); viewport.Truthy() {
		w.listen(viewport, "resize", func(js.Value) {})
	}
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
	var reveal bool
	for {
		g.Call("requestAnimationFrame", frame)
		<-ticks
		if w.Dispatch() {
			return nil
		}
		for _, files := range w.drops {
			w.OnDrop(files)
		}
		w.drops = nil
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
		if width > 0 && height > 0 && !lost {
			if restore {
				if err := gpu.Init(w.ctx); err != nil {
					return err
				}
				restore = false
				display.MaxTexture = gpu.MaxTexture()
			}
			scale := float32(dpr) * w.Scale
			h := float32(height) / scale
			// A second pass uses the new scroll limits and nested viewports.
			if (reveal || h != w.logicalHeight) && w.Input.Editing() {
				w.Input.RevealFocus(h)
			}
			reveal = h != w.logicalHeight && w.Input.Editing()
			if reveal {
				w.invalidate()
			}
			w.logicalHeight = h
			w.touch.Inertia(&w.Config, now)
			w.video.visible = false
			closed, err := draw(int(width), int(height), scale)
			if !w.video.visible {
				w.video.close()
			}
			if closed || err != nil {
				return err
			}
			if w.Renderer == "webgl2" {
				w.resize(int(width), int(height))
				if err := gpu.Draw(display); err != nil {
					return err
				}
			} else {
				damage := software.Redraw(display, &history)
				w.present(display.Pixels, damage)
			}
			w.updateCursor()
			w.syncEditor(doc, rect)
		} else {
			w.video.close()
		}
		if w.OnDemand && !w.touch.Coasting || width == 0 || height == 0 || lost {
			select {
			case <-w.events:
			case <-w.Wake:
			}
		}
	}
}

func (w *Window) resize(width, height int) bool {
	if width != w.width || height != w.height {
		w.width, w.height = width, height
		w.canvas.Set("width", width)
		w.canvas.Set("height", height)
		return true
	}
	return false
}

func (w *Window) present(img *image.RGBA, damage image.Rectangle) {
	width, height := img.Rect.Dx(), img.Rect.Dy()
	if w.resize(width, height) {
		w.pixels = w.ctx.Call("createImageData", width, height)
		damage = img.Rect
	}
	if damage.Empty() {
		return
	}
	// Copy a contiguous band in one crossing, then paint only the dirty box.
	data := w.pixels.Get("data")
	start, end := damage.Min.Y*img.Stride, damage.Max.Y*img.Stride
	pix := img.Pix
	if w.video.visible {
		// ImageData expects straight alpha; retain premultiplied pixels for
		// incremental software rendering.
		if w.straight == nil || w.straight.Rect != img.Rect {
			w.straight = image.NewNRGBA(img.Rect)
		}
		draw.Draw(w.straight, damage, img, damage.Min, draw.Src)
		pix = w.straight.Pix
	}
	js.CopyBytesToJS(data.Call("subarray", start, end), pix[start:end])
	w.ctx.Call("putImageData", w.pixels, 0, 0, damage.Min.X, damage.Min.Y, damage.Dx(), damage.Dy())
}
