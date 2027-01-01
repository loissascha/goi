package goi

import (
	"fmt"
	"github.com/loissascha/goi/internal/a11y"

	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/fileuri"
)

// WindowState reports the title and the most recent state from the desktop.
// Window managers can delay or decline maximize and fullscreen requests.
type WindowState struct {
	CanDragFiles                              bool   // Backend supports outgoing file drags.
	Backend                                   string // actual backend, e.g. goix11 or goiwayland in a goilinux build
	Title                                     string
	DesktopParent                             string // opaque parent for desktop.WithParent, empty when unavailable
	Resizable, Maximized, Fullscreen, Focused bool
	ClientDecorated                           bool // Goi is currently drawing the title bar
}

type windowDriver = backend.Driver

func (s *windowState) backendConfig(o Options) backend.Config {
	s.allowClose = o.OnCloseRequest
	var reader *a11y.Desktop
	var origin func(a11y.Origin)
	if s.reader != nil {
		reader, _ = s.reader.bridge.(*a11y.Desktop)
		origin = func(o a11y.Origin) { s.reader.origin = o }
	}
	return backend.Config{
		ReaderOrigin: origin,
		Reader:       reader,
		CursorHidden: func() bool { return s.hideCursor },
		Cursor:       func() uint8 { return uint8(s.cursor()) },
		AllowClose:   s.requestClose,
		Title:        o.Title, Renderer: o.Renderer, Icon: o.Icon, Width: o.Width, Height: o.Height,
		MinWidth: o.MinWidth, MinHeight: o.MinHeight, MaxWidth: o.MaxWidth, MaxHeight: o.MaxHeight,
		FixedSize: o.FixedSize, Maximized: o.Maximized, Fullscreen: o.Fullscreen, Scale: o.Scale,
		PinchZoom: o.PinchZoom,
		Input:     s.backendInput(),
		Open: func(d backend.Driver, copyText func(string) bool) {
			s.driver, s.copyText = d, copyText
			s.window.CanDragFiles = d.DragFiles != nil
			s.window.Backend = d.Backend
			if s.window.Backend == "" {
				s.window.Backend = Backend
			}
		},
		Dispatch: func() bool {
			a := s.app
			if a == nil || !a.dispatch() {
				return false
			}
			if a.ctx.Err() != nil {
				return true
			}
			if s.requestClose() {
				return true
			}
			a.mu.Lock()
			s.deferredQuit = s.deferredQuit || a.quitting
			a.closing, a.quitting, a.next = false, false, nil
			a.mu.Unlock()
			return false
		},
		State: func(maximized, fullscreen, focused bool) {
			s.window.Maximized, s.window.Fullscreen, s.window.Focused = maximized, fullscreen, focused
		},
	}
}

// Window is a frame-scoped handle. Use it on the Goi frame goroutine only.
type Window struct{ frame *frameState }

// Window returns the same window for every region of the current UI.
func (u *UI) Window() Window { return Window{u.frameState} }

// HideCursor requests an invisible pointer over the content for this frame.
// Call it again each frame while idle. Pointer input continues normally.
// Supported on native X11 and Wayland with the cursor-shape protocol.
func (w Window) HideCursor() {
	if s := w.current(); s != nil {
		s.hideCursor = true
	}
}

// DragFiles offers absolute local paths for copying after a four-point drag.
// Call after declaring the source widget every frame. True means the backend
// started the gesture; only the destination knows whether files were copied.
func (u *UI) DragFiles(id string, paths []string) bool {
	if !u.valid() || u.window == nil || u.window.driver.DragFiles == nil || len(paths) == 0 || !u.State(id).Pressed {
		return false
	}
	i := u.input
	dx, dy := i.x-i.pressX, i.y-i.pressY
	if dx*dx+dy*dy < 16 {
		return false
	}
	data, err := fileuri.Encode(paths, 1<<20)
	if err != nil || !u.window.driver.DragFiles(data) {
		return false
	}
	i.cancelDrag()
	return true
}

func (w Window) current() *windowState {
	if w.frame == nil || w.frame.ended {
		return nil
	}
	return w.frame.window
}

// State returns a snapshot, not a prediction of requests in this frame.
func (w Window) State() WindowState {
	if s := w.current(); s != nil {
		return s.window
	}
	return WindowState{}
}

func (w Window) check(err error) {
	if err != nil && w.frame.err == nil {
		w.frame.err = fmt.Errorf("goi: window: %w", err)
	}
}

// SetTitle changes the window title without changing its application ID.
func (w Window) SetTitle(title string) {
	s := w.current()
	if s == nil || title == s.window.Title {
		return
	}
	if !validTitle(title) {
		w.check(fmt.Errorf("invalid title"))
		return
	}
	if err := s.driver.Title(title); err != nil {
		w.check(err)
		return
	}
	s.window.Title = title
}

// Minimize requests minimization. Wayland leaves reopening to the user.
func (w Window) Minimize() {
	if s := w.current(); s != nil {
		w.check(s.driver.Minimize())
	}
}

// Maximize requests maximization of a resizable window.
func (w Window) Maximize() {
	if s := w.current(); s != nil && s.window.Resizable && !s.window.Maximized && !s.window.Fullscreen {
		w.check(s.driver.Maximize())
	}
}

// Restore returns to normal windowed mode.
func (w Window) Restore() {
	if s := w.current(); s != nil {
		w.check(s.driver.Restore())
	}
}

// SetFullscreen requests entry to or exit from fullscreen.
func (w Window) SetFullscreen(enabled bool) {
	if s := w.current(); s != nil && s.window.Fullscreen != enabled {
		w.check(s.driver.Fullscreen(enabled))
	}
}
