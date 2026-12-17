//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"context"
	"errors"
	"runtime"
	"sync/atomic"
)

// Requests belong to one run. Never execute a stale worker request on a
// later Run, or leave its caller waiting once the main thread stops pumping.
type services struct {
	queue chan func()
	done  chan struct{}
	trays map[*Tray]bool
}

var current atomic.Pointer[services]
var errStopped = errors.New("goicocoa: desktop request requires a running AppKit loop")

// StartServices is called on the AppKit thread. A tray application owns the
// queue across its windows; standalone windows own it until Close.
func StartServices() func() {
	if current.Load() != nil {
		return func() {}
	}
	s := &services{queue: make(chan func(), 32), done: make(chan struct{}), trays: make(map[*Tray]bool)}
	current.Store(s)
	return func() {
		current.Store(nil)
		close(s.done)
		cancelPanel()
		for t := range s.trays {
			t.remove()
		}
	}
}

func serviceRequests() {
	s := current.Load()
	if s == nil {
		return
	}
	for range len(s.queue) {
		(<-s.queue)()
	}
	if activePanel != nil && activePanel.ctx.Err() != nil {
		cancelPanel()
	}
}

// onMain waits for a short setup operation, not for user interaction.
func onMain(ctx context.Context, fn func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s := current.Load()
	if s == nil {
		return errStopped
	}
	if flag(class("NSThread"), "isMainThread") {
		defer pool()()
		return fn()
	}
	result := make(chan error, 1)
	var claimed atomic.Bool
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return errStopped
	case s.queue <- func() {
		if !claimed.CompareAndSwap(false, true) {
			return
		}
		if err := ctx.Err(); err != nil {
			result <- err
		} else {
			result <- fn()
		}
	}:
		Wake()
	}
	select {
	case err := <-result:
		return err
	case <-s.done:
		return errStopped
	case <-ctx.Done():
		// Once setup starts it owns the caller's result variables.
		if claimed.CompareAndSwap(false, true) {
			return ctx.Err()
		}
		return <-result
	}
}

// NSWorkspace's shared workspace and openURL: are thread-safe.
func Launch(ctx context.Context, value string, file bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := loadAppKit(); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer pool()()
	method := "URLWithString:"
	if file {
		method = "fileURLWithPath:"
	}
	u := msg(class("NSURL"), method, str(value))
	if u == 0 || msg(msg(class("NSWorkspace"), "sharedWorkspace"), "openURL:", u)&1 == 0 {
		return errors.New("goicocoa: no application could open the requested resource")
	}
	return nil
}
