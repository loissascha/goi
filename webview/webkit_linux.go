//go:build !android && !sdl3

package webview

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"os"
	"strconv"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/webhost"
	"golang.org/x/sys/unix"
)

type webkit struct {
	id   string
	wake func()
	// Goi thread
	size             image.Point
	scale            float32
	focused, hovered bool
	x, y             float32
	texture          *goi.DynamicImage

	// GTK thread
	win, view  uintptr
	err        error
	generation uint64

	// GTK fills back. Only Goi swaps buffers, before drawing. The
	// renderer may borrow front through the end of the Goi frame.
	mu    sync.Mutex
	front *image.NRGBA
	state State
	back  image.NRGBA
	dirty bool
}

func open(_ *goi.Renderer, id int64, w goi.Waker) (driver, error) {
	switch engine := os.Getenv("GOI_WEBVIEW"); engine {
	case "chromium":
		return openChrome(id, w)
	case "", "webkit":
	default:
		return nil, fmt.Errorf("webview: unknown GOI_WEBVIEW %q", engine)
	}
	if err := startGTK(); err != nil {
		return nil, err
	}
	b := &webkit{id: "webview:" + strconv.FormatInt(id, 10), wake: w.RequestRedraw}
	post(b.create)
	return b, nil
}

// GTK thread only. Register one callback per signal signature, never one
// per instance (purego callback slots cannot be freed).
var views = map[uintptr]*webkit{}
var signals struct{ damage, notify, load, failed, terminated, suppress, copy uintptr }

type gError struct {
	domain  uint32
	code    int32
	message *byte
}

func connectSignals() {
	signals.copy = purego.NewCallback(selectionReady)
	signals.damage = purego.NewCallback(func(_, _, id uintptr) int32 {
		if b := views[id]; b != nil {
			b.capture()
		}
		return 0
	})
	signals.notify = purego.NewCallback(func(_, _, id uintptr) {
		if b := views[id]; b != nil {
			b.publish()
		}
	})
	signals.load = purego.NewCallback(func(_ uintptr, event int32, id uintptr) {
		if b := views[id]; b != nil {
			if event == 0 {
				b.err = nil
			}
			b.generation++
			b.publish()
		}
	})
	signals.failed = purego.NewCallback(func(_ uintptr, _ int32, _ uintptr, e *gError, id uintptr) int32 {
		if b := views[id]; b != nil && !(e.domain == gtk.networkError() && e.code == 302) {
			b.err = errors.New("webview: " + unix.BytePtrToString(e.message))
			b.publish()
		}
		return 1
	})
	signals.terminated = purego.NewCallback(func(_ uintptr, reason int32, id uintptr) {
		if b := views[id]; b != nil {
			b.err = fmt.Errorf("webview: WebKit web process terminated (%d)", reason)
			b.publish()
		}
	})
	signals.suppress = purego.NewCallback(func(_ uintptr) int32 { return 1 })
}

func (b *webkit) create() {
	ctx := gtk.context()
	gtk.sandbox(ctx, 1)
	b.win = gtk.offscreen()
	b.view = gtk.view(ctx)
	gtk.unref(ctx)
	// GtkOffscreenWindow needs Cairo output, not a native GL drawable.
	gtk.acceleration(gtk.settings(b.view), 2)
	views[b.view] = b
	gtk.add(b.win, b.view)
	gtk.connect(b.win, "damage-event", signals.damage, b.view, 0, 0)
	for _, name := range []string{"notify::title", "notify::uri", "notify::is-loading"} {
		gtk.connect(b.view, name, signals.notify, b.view, 0, 0)
	}
	gtk.connect(b.view, "load-changed", signals.load, b.view, 0, 0)
	gtk.connect(b.view, "load-failed", signals.failed, b.view, 0, 0)
	gtk.connect(b.view, "web-process-terminated", signals.terminated, b.view, 0, 0)
	for _, name := range []string{"context-menu", "script-dialog", "run-file-chooser"} {
		gtk.connect(b.view, name, signals.suppress, b.view, 0, 0)
	}
}

func (b *webkit) publish() {
	v := b.view
	s := State{Title: gtk.title(v), URL: gtk.url(v), Loading: gtk.loading(v) != 0, CanGoBack: gtk.canBack(v) != 0, CanGoForward: gtk.canForward(v) != 0, Err: b.err}
	b.mu.Lock()
	changed := s != b.state
	b.state = s
	b.mu.Unlock()
	if changed {
		b.wake()
	}
}

func (b *webkit) close() {
	done := make(chan struct{})
	post(func() {
		delete(views, b.view)
		gtk.destroy(b.win)
		close(done)
	})
	<-done
}

func (b *webkit) hide() {
	if b.focused {
		b.focused = false
		post(func() { b.setFocus(false) })
	}
}

func (b *webkit) command(c webhost.Command) {
	b.generation++
	v := b.view
	// notify::uri and notify::is-loading can precede WEBKIT_LOAD_STARTED.
	if c.Kind == "url" || c.Kind == "html" || c.Kind == "reload" {
		b.err = nil
	}
	switch c.Kind {
	case "url":
		gtk.load(v, c.Data)
	case "html":
		gtk.html(v, c.Data, 0)
	case "eval":
		gtk.eval(v, c.Data, -1, 0, 0, 0, 0, 0)
	case "back":
		gtk.back(v)
	case "forward":
		gtk.forward(v)
	case "reload":
		gtk.reload(v)
	case "stop":
		gtk.stop(v)
	}
}

var errViewport = errors.New("webview: viewport exceeds 8192 per side or 16 megapixels")

func (b *webkit) update(u *goi.UI, _ *goi.Renderer, f webhost.Frame, r goi.Rect, p goi.Pointer) State {
	size, scale := f.Box.Size(), u.Scale()
	oversized := size.X > 8192 || size.Y > 8192 || size.X*size.Y > 16<<20
	if !oversized && (b.size != size || b.scale != scale) {
		b.size, b.scale = size, scale
		post(func() {
			gtk.zoom(b.view, float64(scale))
			gtk.size(b.view, int32(size.X), int32(size.Y))
			gtk.show(b.win)
		})
	}
	if cmds := f.Commands; len(cmds) > 0 {
		if c := cmds[0]; c.Kind == "html" || c.Kind == "url" {
			b.mu.Lock()
			b.state = State{Loading: true}
			if c.Kind == "url" {
				b.state.URL = c.Data
			}
			b.mu.Unlock()
		}
		post(func() {
			for _, c := range cmds {
				b.command(c)
			}
		})
	}
	if oversized {
		b.hide()
		return State{Err: errViewport}
	}
	b.input(u, p)
	b.mu.Lock()
	s := b.state
	if b.dirty {
		b.dirty = false
		if b.front == nil || b.front.Rect != b.back.Rect {
			b.front = &image.NRGBA{}
			b.texture = goi.NewDynamicImage(b.front)
		} else {
			b.texture.MarkDirty()
		}
		*b.front, b.back = b.back, *b.front
	}
	b.mu.Unlock()
	if b.texture != nil {
		if err := u.DrawImage(b.texture, r, goi.ImageStretch); err != nil {
			s.Err = err
		}
	}
	return s
}

func (b *webkit) capture() {
	surface := gtk.surface(b.win)
	if surface == 0 {
		return
	}
	img := gtk.mapImage(surface, 0)
	defer gtk.unmap(surface, img)
	gtk.flush(img)
	w, h, stride := int(gtk.width(img)), int(gtk.height(img)), int(gtk.stride(img))
	format := gtk.format(img)
	data := gtk.data(img)
	if data == nil || w <= 0 || h <= 0 || w > 8192 || h > 8192 || w*h > 16<<20 || stride < w*4 || format < 0 || format > 1 {
		b.err = errors.New("webview: unsupported Cairo surface")
		b.publish()
		return
	}
	src := unsafe.Slice(data, h*stride)
	b.mu.Lock()
	if b.back.Rect.Size() != image.Pt(w, h) {
		b.back = *image.NewNRGBA(image.Rect(0, 0, w, h))
	}
	copyCairo(&b.back, src, stride)
	// GTK can report full-window damage repeatedly during scrollbar
	// animations, even when the offscreen pixels haven't changed.
	if !b.dirty && b.front != nil && b.front.Rect == b.back.Rect && bytes.Equal(b.front.Pix, b.back.Pix) {
		b.mu.Unlock()
		return
	}
	wake := !b.dirty
	b.dirty = true
	b.mu.Unlock()
	if wake {
		b.wake()
	}
}

// The GTK toplevel is opaque. Cairo RGB24/ARGB32 uses native-endian
// 0xXXRRGGBB; the unused byte of RGB24 need not be 255.
func copyCairo(dst *image.NRGBA, src []byte, stride int) {
	for y := 0; y < dst.Rect.Dy(); y++ {
		d := dst.Pix[y*dst.Stride:][:dst.Rect.Dx()*4]
		s := src[y*stride:][:len(d)]
		for i := 0; i < len(d); i += 4 {
			_ = d[i+3]
			d[i], d[i+1], d[i+2], d[i+3] = s[i+2], s[i+1], s[i], 255
		}
	}
}
