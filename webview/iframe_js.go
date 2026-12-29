//go:build !sdl3

package webview

import (
	"errors"
	"fmt"
	"syscall/js"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/webhost"
)

const interactive = false

type iframe struct {
	canvas, node js.Value
	listener     js.Func
	state        State
	history      []webhost.Command
	index        int
}

func open(_ *goi.Renderer, _ int64, w goi.Waker) (driver, error) {
	doc := js.Global().Get("document")
	b := &iframe{canvas: doc.Call("querySelector", "canvas#goi"), node: doc.Call("createElement", "iframe"), index: -1}
	// In particular, srcdoc scripts must not inherit the Goi application's origin.
	b.node.Call("setAttribute", "sandbox", "allow-scripts allow-forms")
	b.node.Set("title", "Web content")
	b.listener = js.FuncOf(func(_ js.Value, args []js.Value) any {
		b.state.Loading = false
		w.RequestRedraw()
		return nil
	})
	b.node.Call("addEventListener", "load", b.listener)
	doc.Get("body").Call("append", b.node)
	return b, nil
}

func (b *iframe) hide() { b.node.Get("style").Set("display", "none") }
func (b *iframe) close() {
	b.node.Call("removeEventListener", "load", b.listener)
	b.listener.Release()
	b.node.Call("remove")
}

func (b *iframe) update(_ *goi.UI, _ *goi.Renderer, f webhost.Frame, _ goi.Rect, _ goi.Pointer) State {
	rect := b.canvas.Call("getBoundingClientRect")
	x := rect.Get("width").Float() / b.canvas.Get("width").Float()
	y := rect.Get("height").Float() / b.canvas.Get("height").Float()
	r, c := f.Box, f.Clip
	style := fmt.Sprintf("position:fixed;z-index:1;border:0;left:%fpx;top:%fpx;width:%fpx;height:%fpx;clip-path:inset(%fpx %fpx %fpx %fpx)",
		rect.Get("left").Float()+float64(r.Min.X)*x, rect.Get("top").Float()+float64(r.Min.Y)*y,
		float64(r.Dx())*x, float64(r.Dy())*y, float64(c.Min.Y-r.Min.Y)*y, float64(r.Max.X-c.Max.X)*x, float64(r.Max.Y-c.Max.Y)*y, float64(c.Min.X-r.Min.X)*x)
	b.node.Get("style").Set("cssText", style)
	for _, cmd := range f.Commands {
		switch cmd.Kind {
		case "url", "html":
			b.history = append(b.history[:b.index+1], cmd)
			b.index++
		case "back":
			if b.index <= 0 {
				continue
			}
			b.index--
		case "forward":
			if b.index+1 >= len(b.history) {
				continue
			}
			b.index++
		case "reload":
			if b.index < 0 {
				continue
			}
		case "eval", "stop":
			b.state.Err = errors.New("webview: " + cmd.Kind + " unavailable in a sandboxed iframe")
			continue
		}
		b.state = State{Loading: true, CanGoBack: b.index > 0, CanGoForward: b.index+1 < len(b.history)}
		source := b.history[b.index]
		if source.Kind == "html" {
			b.node.Set("srcdoc", source.Data)
			b.state.URL = "about:srcdoc"
		} else {
			b.node.Set("src", source.Data)
			b.node.Call("removeAttribute", "srcdoc")
			b.state.URL = source.Data
		}
	}
	return b.state
}
