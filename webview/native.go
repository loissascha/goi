//go:build !sdl3 && (darwin || linux || js || (windows && amd64))

package webview

import (
	"image"
	"math"
	"runtime"
	"strconv"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/webhost"
)

type driver interface {
	update(*goi.UI, *goi.Renderer, webhost.Frame, goi.Rect, goi.Pointer) State
	hide()
	close()
}

type surface View

func (s *surface) Hide() {
	if s.host != nil {
		s.host.hide()
	}
}
func (s *surface) Detach() {
	s.wake = goi.Waker{}
	if s.host != nil {
		s.host.close()
		s.host = nil
	}
	if !s.closed && s.source.Kind != "" {
		s.pending = []webhost.Command{s.source}
		s.state = State{Loading: true}
	}
}

func (v *View) layout(u *goi.UI, height float32) {
	s := (*surface)(v)
	if !u.TrackSurface(s) {
		if v.state.Err != ErrUnsupported {
			u.RequestRedraw()
		}
		v.state = State{Err: ErrUnsupported}
		return
	}
	id := "webview:" + strconv.FormatInt(v.id, 10)
	draw := func(r *goi.Renderer, b goi.Rect, p goi.Pointer) error {
		edge := func(x float32) int { return int(math.Ceil(float64(x*u.Scale()) - .5)) }
		box := image.Rect(edge(b.X), edge(b.Y), edge(b.X+b.W), edge(b.Y+b.H))
		clip := box.Intersect(r.ClipPixels())
		if clip.Empty() || v.closed {
			return nil
		}
		r.ShowSurface(s)
		if v.host == nil {
			if v.state.Err != nil {
				return nil
			}
			host, err := open(r, v.id, u.Waker())
			if err != nil {
				v.state = State{Err: err}
				u.RequestRedraw()
				return nil
			}
			v.host = host
		}
		prev := v.state
		v.state = v.host.update(u, r, webhost.Frame{ID: v.id, Box: box, Clip: clip, Commands: v.pending}, b, p)
		v.pending = nil
		// Controls rendered before this view read the last frame's state.
		if prev.Title != v.state.Title || prev.Loading != v.state.Loading || prev.URL != v.state.URL ||
			prev.CanGoBack != v.state.CanGoBack || prev.CanGoForward != v.state.CanGoForward || (prev.Err == nil) != (v.state.Err == nil) {
			u.RequestRedraw()
		}
		// Mobile and Chromium publish state changes through the window waker.
		if runtime.GOOS == "darwin" || runtime.GOOS == "windows" || runtime.GOOS == "js" {
			u.RequestRedrawAfter(150 * time.Millisecond)
		}
		return nil
	}
	if interactive {
		u.InteractiveCanvas(id, height, draw, goi.CanvasOptions{CaptureWheel: true, UseSpace: true})
	} else {
		u.Canvas(height, func(r *goi.Renderer, b goi.Rect) error { return draw(r, b, goi.Pointer{}) })
	}
}
