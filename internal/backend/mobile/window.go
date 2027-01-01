//go:build !sdl3

// Package mobile connects a native mobile view to the Go frame goroutine.
package mobile

import (
	"context"
	"errors"
	"fmt"
	"image"
	"sync/atomic"
	"time"

	"github.com/loissascha/goi/desktop"
	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/software"
	"github.com/loissascha/goi/internal/subtitle"
)

type Window struct {
	backend.Config
	Frame    *render.Frame
	Draw     func(int, int, float32, float32, float32) (bool, error)
	Wake     <-chan struct{}
	OnDemand bool
	Interval time.Duration

	requests          chan request
	done              chan struct{}
	history           render.History
	gpu               graphicsDevice
	touch             backend.Touch
	next              time.Time
	height            float32
	systemScale       float32
	editorFlags       int
	preview           backend.EditorText
	showKeyboard      bool
	revealCaret       bool
	video             Video
	reportVideo       func(int, int, int, int)
	controlVideo      func(int, int)
	reportAudio       func(backend.AudioSelection)
	backgroundCommand func() Video
	browsers          map[int64]*Browser
	browserDirty      bool
}

// Video describes the single native texture for the current mobile frame.
type Video struct {
	Background       bool
	AudioID          int
	Volume, Speed    float32
	ID, Seek, Serial int32
	Source           string
	Play             bool
	Box, Clip        image.Rectangle
	Subtitles        *subtitle.Track
}

// PresentVideo is called from the window's layout goroutine.
func PresentVideo(v Video, report func(int, int, int, int), control func(int, int), audio func(backend.AudioSelection), background func() Video) {
	if w := active.Load(); w != nil && !v.Clip.Empty() {
		w.video, w.reportVideo, w.controlVideo = v, report, control
		w.reportAudio = audio
		w.backgroundCommand = background
	}
}

type request struct {
	run func(*Window) (bool, error)
	ack chan struct{}
}

var active atomic.Pointer[Window]
var redraw = make(chan struct{}, 1)
var mainCalls <-chan func() // UIKit services requested from inside a frame

// Coalesce wakes until the native notifier requests another draw.
func wake() {
	select {
	case redraw <- struct{}{}:
	default:
	}
}

// Process input and drawing on the goroutine that entered goi.Run. The
// native UI thread owns the bitmap until this synchronous call returns.
func dispatch(fn func(*Window) (bool, error)) {
	w := active.Load()
	if w == nil {
		return
	}
	r := request{fn, make(chan struct{})}
	select {
	case w.requests <- r:
		for {
			select {
			case <-r.ack:
				return
			case call := <-mainCalls:
				call()
			}
		}
	case <-w.done:
	}
}

type graphicsDevice interface {
	Name() string
	Present(*render.Frame, *render.History, *image.RGBA, bool) (bool, error)
	Close()
}

type surfaceDevice interface {
	Name() string
	RenderSurface(*render.Frame, *render.History) (image.Rectangle, error)
	Read(*image.RGBA, image.Rectangle) error
	Close()
}

// Android's view consumes a bitmap; UIKit can present directly to a layer.
type bitmapGPU struct{ surfaceDevice }

func (d bitmapGPU) Present(f *render.Frame, h *render.History, dst *image.RGBA, fresh bool) (bool, error) {
	damage, err := d.RenderSurface(f, h)
	if fresh {
		damage = dst.Rect
	}
	if err == nil && !damage.Empty() {
		err = d.Read(dst, damage)
	}
	return !damage.Empty(), err
}

func (w *Window) RendererName() string {
	if w.gpu != nil {
		return gpuAPI + ": " + w.gpu.Name()
	}
	return "software"
}

func (w *Window) initGraphics(open func() (graphicsDevice, error)) error {
	switch w.Renderer {
	case "", "software":
		return nil
	case "auto", gpuAPI:
	default:
		return fmt.Errorf("goi mobile: unsupported renderer %q", w.Renderer)
	}
	gpu, err := open()
	if err != nil {
		if w.Renderer == "auto" {
			return nil
		}
		return fmt.Errorf("goi mobile: %s: %w", gpuAPI, err)
	}
	w.gpu = gpu
	w.Frame.LinearImages = true
	return nil
}

func Run(w *Window) error {
	if err := w.initGraphics(openGPU); err != nil {
		return err
	}
	// EGL stays current on this goroutine's locked OS thread. JNI only
	// lends the destination pixels for the duration of a frame request.
	defer func() {
		if w.gpu != nil {
			w.gpu.Close()
		}
	}()
	w.requests = make(chan request)
	w.done = make(chan struct{})
	w.touch.Base = w.Scale
	if !active.CompareAndSwap(nil, w) {
		return errors.New("goi mobile: window already running")
	}
	defer func() { active.Store(nil); close(w.done) }()
	noop := func() error { return nil }
	w.Open(backend.Driver{Title: func(string) error { return nil }, Minimize: noop, Maximize: noop, Restore: noop, Fullscreen: func(enabled bool) error {
		w.Fullscreen = enabled
		return nil
	}}, func(text string) bool { return desktop.WriteText(context.Background(), text) == nil })
	wake()
	for {
		select {
		case <-w.Wake:
			wake()
		case r := <-w.requests:
			closed, err := r.run(w)
			close(r.ack)
			if closed || err != nil {
				return err
			}
		}
	}
}

// Cold-start URLs can arrive before Run has registered the window. Keep
// the most recent activation until the next layout on the Go goroutine.
var pendingURL atomic.Pointer[string]

func receiveURL(raw string) {
	pendingURL.Store(&raw)
	wake()
}

// Flags shared with the native views. A zero result means to retain the bitmap
// and wait for input, a resize or an explicit application wake.
const (
	again         = 1
	editor        = 2
	multiline     = 4
	showIME       = 8
	textChanged   = 16
	videoChanged  = 32
	immersive     = 64
	pixelsChanged = 128
	// Bits 8 through 13 are reserved by the iOS host.
	formEditor = 1 << 14
	nextEditor = 1 << 15
)

func (w *Window) frame(dst *image.RGBA, density float32, fresh, focused bool, now time.Time) (int, bool, error) {
	if w.Dispatch() {
		return 0, true, nil
	}
	if !fresh && now.Before(w.next) {
		return w.editorFlags | again, false, nil
	}
	flags := 0
	w.next = now.Add(w.Interval)
	w.State(false, w.Fullscreen, focused)
	w.touch.Inertia(&w.Config, now)
	if raw := pendingURL.Swap(nil); raw != nil && w.Input.OpenURL != nil {
		w.Input.OpenURL(*raw)
	}
	scale := density * w.Scale
	width, height := dst.Rect.Dx(), dst.Rect.Dy()
	h := float32(height) / scale
	resized := h != w.height
	w.height = h
	previous, oldReport := w.video, w.reportVideo
	w.video, w.reportVideo, w.controlVideo = Video{}, nil, nil
	w.reportAudio = nil
	w.backgroundCommand = nil
	closed, err := w.Draw(width, height, float32(width)/scale, h, scale)
	if closed || err != nil {
		return 0, closed, err
	}
	// Keyboard and rotation changes can reflow the text and change the
	// scroll limits. Reveal against the new layout, then paint that offset.
	if w.Input.Editing() && (resized || w.revealCaret) {
		_, y, _, line := w.Input.TextCaret()
		if resized || line > 0 && (y < 0 || y+line > h) {
			w.Input.RevealFocus(h)
			flags |= again
		}
	}
	w.revealCaret = false
	if oldReport != nil && previous.ID != w.video.ID {
		oldReport(16, -1, 0, 0)
	}
	if w.video != previous || fresh && w.video.ID != 0 {
		flags |= videoChanged
	}
	if w.browserDirty || fresh && len(w.browsers) > 0 {
		flags |= 8192
	}
	changed, err := w.present(dst, fresh)
	if err != nil {
		return 0, false, err
	}
	if changed {
		flags |= pixelsChanged
	}
	if !w.OnDemand || w.touch.Coasting {
		flags |= again
	}
	w.editorFlags = 0
	if w.Input.Editing() {
		w.editorFlags = editor
		if w.Input.Multiline() {
			w.editorFlags |= multiline
		} else if w.Input.FormFields != nil {
			inForm, next := w.Input.FormFields()
			if inForm {
				w.editorFlags |= formEditor
			}
			if next {
				w.editorFlags |= nextEditor
			}
		}
		if w.showKeyboard {
			flags |= showIME
		}
	}
	if w.Fullscreen {
		w.editorFlags |= immersive
	}
	w.showKeyboard = false
	if text := w.Input.EditorText(); text != w.preview {
		w.preview = text
		flags |= textChanged
	}
	return flags | w.editorFlags, false, nil
}

func (w *Window) present(dst *image.RGBA, fresh bool) (bool, error) {
	if w.gpu != nil {
		changed, err := w.gpu.Present(w.Frame, &w.history, dst, fresh)
		if err == nil || w.Renderer != "auto" {
			return changed, err
		}
		// A full-size surface or atlas may exceed device limits even if
		// the initial context worked. Rebuild on the next native frame:
		// RenderSurface may have transferred the display list to history.
		w.gpu.Close()
		w.gpu = nil
		w.history = render.History{}
		w.Frame.LinearImages = false
		wake()
		return false, nil
	}
	damage := software.Redraw(w.Frame, &w.history)
	if fresh {
		damage = dst.Rect
	}
	if !damage.Empty() {
		src := w.Frame.Pixels
		for y := damage.Min.Y; y < damage.Max.Y; y++ {
			i := dst.PixOffset(damage.Min.X, y)
			j := src.PixOffset(damage.Min.X, y)
			copy(dst.Pix[i:i+4*damage.Dx()], src.Pix[j:])
		}
	}
	return !damage.Empty(), nil
}

func (w *Window) event(kind, id int, x, y float32, text string) (bool, error) {
	in := &w.Input
	switch kind {
	case 0, 1, 2, 3:
		name := [...]string{"pointerdown", "pointerup", "pointermove", "pointercancel"}[kind]
		w.touch.Handle(&w.Config, func() { w.showKeyboard = in.Editing() }, name, id, x, y, time.Now())
	case 4:
		w.showKeyboard = false
		w.touch.Reset()
		in.Blur()
		w.State(false, w.Fullscreen, false)
	case 5:
		if in.Back() {
			return false, nil
		}
		if w.Fullscreen {
			w.Fullscreen = false
			return false, nil
		}
		return w.AllowClose(), nil
	case 6:
		return true, nil
	case 7:
		in.Text(text)
	case 17: // Android composing text is provisional until commit/finish.
		if in.Preedit != nil {
			in.Preedit(text, id, 0)
		}
	case 9:
		if w.touch.Hold(&w.Config) {
			w.showKeyboard = in.Editing()
		}
	case 10:
		in.MoveHandle(id, x/w.Scale, y/w.Scale)
	case 11:
		switch id {
		case 1:
			in.Key(backend.KeyCut, false)
		case 2:
			in.Key(backend.KeyCopy, false)
		case 3:
			in.Paste(func() (string, error) { return desktop.ReadText(context.Background()) })
		case 4:
			in.Key(backend.KeySelectAll, false)
		}
	case 16: // IME Next, distinct from hardware Enter and Tab.
		in.NextField(w.height)
		w.revealCaret = true
		w.showKeyboard = true
	case 12: // D-pad, separate from editor and hardware keyboard keys.
		switch id {
		case 0:
			in.DPad(backend.KeyNone, w.height)
		case 19, 20, 21, 22:
			keys := [...]backend.Key{backend.KeyUp, backend.KeyDown, backend.KeyLeft, backend.KeyRight}
			in.DPad(keys[id-19], w.height)
		case 23:
			in.DPad(backend.KeyEnter, w.height)
			w.showKeyboard = in.Editing() && w.editorFlags&editor != 0
		}
	case 8:
		switch id {
		case 67:
			in.Key(backend.KeyBackspace, false)
		case 112:
			in.Key(backend.KeyDelete, false)
		case 66:
			in.Key(backend.KeyEnter, false)
		case 61:
			in.Tab(false, w.height)
		case 19:
			in.Key(backend.KeyUp, false)
		case 20:
			in.Key(backend.KeyDown, false)
		case 21:
			in.Key(backend.KeyLeft, false)
		case 22:
			in.Key(backend.KeyRight, false)
		case 111:
			in.Escape()
		}
	}
	return false, nil
}
