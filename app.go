package goi

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"sync"

	"github.com/loissascha/goi/desktop"
	"github.com/loissascha/goi/internal/platform"
)

// AppOptions supplies defaults for windows and the optional tray. By default
// the app waits for another OpenWindow or Quit after its window closes.
type AppOptions struct {
	ID, Name              string
	Icon                  image.Image
	QuitOnLastWindowClose bool
}

// PrefersDark queries the system appearance for choosing a theme at startup.
// It returns true if the preference is unavailable or unspecified.
func PrefersDark() bool { return desktop.PrefersDark() }

type MenuItem = desktop.MenuItem

// TrayOptions configures an application-owned tray. Activate handles a
// primary click. Menu callbacks and Activate run serially with UI frames.
type TrayOptions struct {
	Icon     image.Image
	Title    string
	Activate func()
	Menu     []MenuItem
}

type windowRequest struct {
	options Options
	frame   func(*UI)
}

// App owns at most one open window and an optional tray across window closes.
// Construct with NewApp. Call Run once on the main goroutine.
type App struct {
	surface                  any
	transparent              bool
	group                    *WindowGroup
	options                  AppOptions
	ctx                      context.Context
	cancel                   context.CancelFunc
	wake                     chan struct{}
	actions                  chan func()
	mu                       sync.Mutex
	tray                     *TrayOptions
	started, active, closing bool
	quitting                 bool
	next                     *windowRequest
	wakeWindow               func()
	err                      error
}

func NewApp(o AppOptions) *App {
	if o.ID == "" {
		o.ID = filepath.Base(os.Args[0])
	}
	if o.Name == "" {
		o.Name = o.ID
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &App{options: o, ctx: ctx, cancel: cancel, wake: make(chan struct{}, 1), actions: make(chan func(), 32)}
}

// SetTray requests registration at startup. Run returns a registration error
// rather than leaving an inaccessible process when no tray is available.
func (a *App) SetTray(t TrayOptions) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.started {
		return errors.New("goi: configure tray before App.Run")
	}
	if t.Icon == nil {
		t.Icon = a.options.Icon
	}
	if t.Title == "" {
		t.Title = a.options.Name
	}
	a.tray = &t
	return nil
}

// signalLocked wakes the application or window loop. Hold mu so the
// backend cannot release its wake resources mid-call.
func (a *App) signalLocked() {
	if a.wakeWindow != nil {
		a.wakeWindow()
		return
	}
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

func (a *App) setWake(fn func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.wakeWindow = fn
	if fn != nil && (a.closing || len(a.actions) > 0 || a.ctx.Err() != nil) {
		fn()
	}
}

// OpenWindow schedules a window, including before Run or from a worker.
// Returns false if a window is already open or pending, or the app has quit.
func (a *App) OpenWindow(o Options, frame func(*UI)) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ctx.Err() != nil || a.next != nil || (a.active && !a.closing) || frame == nil {
		return false
	}
	if o.AppID == "" {
		o.AppID = a.options.ID
	}
	if o.Title == "" {
		o.Title = a.options.Name
	}
	if o.Icon == nil {
		o.Icon = a.options.Icon
	}
	a.next = &windowRequest{o, frame}
	a.signalLocked()
	return true
}

// CloseWindow cancels a pending open or closes the current window. It can
// be followed by OpenWindow to replace the window after teardown.
func (a *App) CloseWindow() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.next = nil
	a.closing = a.active
	a.signalLocked()
}

// Quit stops the app, including while no window is open. Safe from any goroutine.
func (a *App) Quit() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active {
		a.closing, a.quitting = true, true
	} else {
		a.cancel()
	}
	a.signalLocked()
}

func (a *App) dispatch() bool {
	// Bound the batch so a stream of tray events cannot starve window I/O.
	for range len(a.actions) {
		if a.ctx.Err() != nil {
			return true
		}
		(<-a.actions)()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.closing || a.ctx.Err() != nil
}

func (a *App) forwardTray(t *desktop.Tray) {
	for {
		var fn func()
		select {
		case <-a.ctx.Done():
			return
		case <-t.Activated:
			fn = a.tray.Activate
		case fn = <-t.Actions:
		case <-t.Done:
			// The Win32 tray thread may unregister itself before this
			// worker observes the same application cancellation.
			if Backend == "goiwin32" && a.ctx.Err() != nil {
				return
			}
			a.mu.Lock()
			a.err = errors.New("goi: tray connection lost")
			a.mu.Unlock()
			a.Quit()
			return
		}
		if fn == nil {
			continue
		}
		select {
		case <-a.ctx.Done():
			return
		case a.actions <- fn:
			a.mu.Lock()
			a.signalLocked()
			a.mu.Unlock()
		}
	}
}

// Run starts without a window unless OpenWindow has been called. With no
// window it sleeps until a tray action, OpenWindow or Quit wakes it.
func (a *App) Run() error {
	a.mu.Lock()
	if a.started {
		a.mu.Unlock()
		return errors.New("goi: App.Run called twice")
	}
	a.started = true
	a.mu.Unlock()
	defer a.cancel()
	if a.ctx.Err() != nil {
		return nil
	}
	wait, stop, err := a.platformApp().StartLoop()
	if err != nil {
		return err
	}
	defer stop()
	if t := a.tray; t != nil {
		tray, err := desktop.NewTray(a.ctx, desktop.TrayIcon{ID: a.options.ID, Title: t.Title, Image: t.Icon, Menu: t.Menu})
		if err != nil {
			if a.ctx.Err() != nil {
				return nil
			}
			return err
		}
		var workers sync.WaitGroup
		workers.Go(func() { a.forwardTray(tray) })
		defer func() { a.cancel(); workers.Wait(); tray.Close() }()
	}
	for {
		a.dispatch()
		a.mu.Lock()
		if a.ctx.Err() != nil {
			err := a.err
			a.mu.Unlock()
			return err
		}
		req := a.next
		a.next = nil
		a.active = req != nil
		a.mu.Unlock()
		if req == nil {
			wait()
			continue
		}
		err := runWindow(req.options, req.frame, a)
		a.mu.Lock()
		a.active, a.closing = false, false
		if a.quitting {
			a.cancel()
		}
		last := a.next == nil && a.options.QuitOnLastWindowClose
		a.mu.Unlock()
		if err != nil {
			return err
		}
		if last {
			return nil
		}
	}
}

func (a *App) platformApp() *platform.App {
	if a == nil {
		return nil
	}
	p := &platform.App{Surface: a.surface, Name: a.options.Name, Tray: a.tray != nil, Wake: a.wake, SetWake: a.setWake, Quit: a.Quit,
		HasWake: func() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.wakeWindow != nil },
	}
	if a.group != nil && Backend == "goicocoa" {
		p.Group = &a.group.loop
		p.Quit = a.group.Quit
	}
	return p
}
