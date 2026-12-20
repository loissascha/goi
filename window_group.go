package goi

import (
	"errors"
	"fmt"
	"sync"

	"github.com/loissascha/goi/internal/platform"
)

// SupportsMultiWindow reports whether this build supports simultaneous native windows.
const SupportsMultiWindow = Backend == "goilinux" || Backend == "goix11" || Backend == "goiwayland" || Backend == "goiwin32" || Backend == "goicocoa"

// WindowGroup runs independently closable windows with serialized application
// callbacks. Construct with NewWindowGroup. Call Run once from main. The other
// methods are safe from callbacks and workers. Never wait for another window's
// callback inside a callback.
type WindowGroup struct {
	loop             platform.Group
	callbacks        sync.Mutex
	mu               sync.Mutex
	windows          map[string]*groupWindow
	started, stopped bool
	done             chan struct{}
	err              error
}

type groupWindow struct {
	windowRequest
	app *App
}

func NewWindowGroup() *WindowGroup {
	return &WindowGroup{windows: make(map[string]*groupWindow), done: make(chan struct{})}
}

// Open reserves id until teardown completes. It rejects unsupported builds,
// empty or duplicate IDs, nil callbacks and stopped groups. Run reports
// asynchronous startup and rendering errors.
func (g *WindowGroup) Open(id string, o Options, frame func(*UI)) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !SupportsMultiWindow || id == "" || frame == nil || g.stopped || g.windows[id] != nil {
		return false
	}
	w := &groupWindow{windowRequest: windowRequest{o, frame}}
	g.windows[id] = w
	if g.started {
		g.redrawLocked("")
		g.startLocked(id, w)
	}
	return true
}

// IsOpen includes queued windows and windows still closing.
func (g *WindowGroup) IsOpen(id string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.windows[id] != nil
}

// RequestRedraw wakes one window, or all windows for an empty id.
func (g *WindowGroup) RequestRedraw(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.redrawLocked(id)
}

func (g *WindowGroup) redrawLocked(id string) {
	for key, w := range g.windows {
		if a := w.app; a != nil && (id == "" || key == id) {
			a.mu.Lock()
			a.signalLocked()
			a.mu.Unlock()
		}
	}
}

// Close cancels a queued window or requests a normal, vetoable close.
func (g *WindowGroup) Close(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closeLocked(id)
}

func (g *WindowGroup) closeLocked(id string) {
	if w := g.windows[id]; w != nil {
		if w.app == nil {
			delete(g.windows, id)
		} else {
			w.app.CloseWindow()
		}
	}
}

// Quit requests Close for every current window. A veto keeps that window
// running; windows which accepted the request remain closed.
func (g *WindowGroup) Quit() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for id := range g.windows {
		g.closeLocked(id)
	}
}

// Run starts queued windows and waits for the last one to finish. A backend
// error stops the other loops without asking for close confirmation.
func (g *WindowGroup) Run() error {
	g.mu.Lock()
	if g.started {
		g.mu.Unlock()
		return errors.New("goi: WindowGroup.Run called twice")
	}
	g.started = true
	if !SupportsMultiWindow || len(g.windows) == 0 {
		g.stopped = true
		g.mu.Unlock()
		if !SupportsMultiWindow {
			return fmt.Errorf("goi: %s does not support simultaneous windows", Backend)
		}
		return nil
	}
	for id, w := range g.windows {
		g.startLocked(id, w)
	}
	g.mu.Unlock()
	g.loop.Wait(g.done)
	return g.err
}

func (g *WindowGroup) startLocked(id string, w *groupWindow) {
	a := NewApp(AppOptions{})
	a.active = true
	a.group = g
	w.app = a
	go func() {
		err := runWindow(w.options, w.frame, a)
		a.cancel()
		g.mu.Lock()
		defer g.mu.Unlock()
		delete(g.windows, id)
		if err != nil && g.err == nil {
			g.err = fmt.Errorf("goi: window %q: %w", id, err)
			g.stopped = true
			for _, peer := range g.windows {
				peer.app.cancel()
			}
		}
		g.redrawLocked("")
		if len(g.windows) == 0 {
			g.stopped = true
			close(g.done)
		}
	}()
}
