//go:build !sdl3

package web

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"syscall/js"

	"github.com/loissascha/goi/desktop"
)

func (w *Window) setFocused(focused bool) {
	w.focused = focused
	w.State(false, w.fullscreen, focused)
}

func (w *Window) setFullscreen(on bool) error {
	g := js.Global()
	doc := g.Get("document")
	target, method := doc, "exitFullscreen"
	if on {
		target, method = doc.Get("documentElement"), "requestFullscreen"
	}
	if target.Get(method).Truthy() {
		target.Call(method).Call("catch", g.Get("console").Get("warn"))
	}
	return nil
}

func (w *Window) bindServices(doc js.Value) {
	if img := w.Icon; img != nil && img.Bounds().Dx() == img.Bounds().Dy() && img.Bounds().Dx() <= 1024 {
		var buf bytes.Buffer
		if png.Encode(&buf, img) == nil {
			link := doc.Call("createElement", "link")
			link.Set("rel", "icon")
			link.Set("href", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(buf.Bytes()))
			doc.Get("head").Call("appendChild", link)
			if placeholder := doc.Call("getElementById", "goi-placeholder-icon"); placeholder.Truthy() {
				placeholder.Call("remove")
			}
			w.cleanup = append(w.cleanup, func() { link.Call("remove") })
		}
	}
	w.listen(doc, "fullscreenchange", func(js.Value) {
		w.fullscreen = doc.Get("fullscreenElement").Truthy()
		w.State(false, w.fullscreen, w.focused)
	})
	w.listen(w.canvas, "dragover", func(e js.Value) {
		e.Call("preventDefault")
		if w.OnDrop != nil {
			e.Get("dataTransfer").Set("dropEffect", "copy")
		}
	})
	w.listen(w.canvas, "drop", func(e js.Value) {
		e.Call("preventDefault")
		if w.OnDrop != nil {
			files := desktop.BrowserDocuments(e.Get("dataTransfer").Get("files"))
			if len(files) > 0 {
				w.drops = append(w.drops, files)
			}
		}
	})
}
