//go:build !ios && !sdl3 && !gogpu

package platform

import (
	"sync"

	"github.com/loissascha/goi/internal/backend/cocoa"
)

// WindowGroup workers own the Go window lifetimes. Hand off all native
// setup, callbacks and teardown to the original AppKit thread in Wait.
type Group struct {
	mu      sync.Mutex
	pending []*cocoaRequest
	waiting chan struct{}
	pumping bool
}

type cocoaRequest struct {
	window *Window
	result chan error
}

func (g *Group) submit(w *Window) error {
	r := &cocoaRequest{w, make(chan error, 1)}
	g.mu.Lock()
	g.pending = append(g.pending, r)
	if g.waiting != nil {
		close(g.waiting)
		g.waiting = nil
	}
	if g.pumping {
		cocoa.Wake()
	}
	g.mu.Unlock()
	return <-r.result
}

func (g *Group) Wait(done <-chan struct{}) {
	var loops []*cocoa.Loop
	owners := make(map[*cocoa.Loop]*cocoaRequest)
	for {
		g.mu.Lock()
		pending := g.pending
		g.pending = nil
		g.pumping = len(loops) != 0 && len(pending) == 0
		if len(loops) == 0 && len(pending) == 0 {
			// A worker can fail validation before it even reaches submit.
			// Don't initialize AppKit until there is a real window to open.
			wait := make(chan struct{})
			g.waiting = wait
			g.mu.Unlock()
			select {
			case <-done:
				return
			case <-wait:
				continue
			}
		}
		g.mu.Unlock()
		if len(pending) != 0 {
			for _, r := range pending {
				l, err := openCocoa(r.window)
				if err != nil {
					r.result <- err
					continue
				}
				loops = append(loops, l)
				owners[l] = r
			}
			continue
		}
		cocoa.StepWindows(loops)
		live := loops[:0]
		for _, l := range loops {
			if !l.Closed && l.Err == nil {
				live = append(live, l)
				continue
			}
			r := owners[l]
			delete(owners, l)
			r.result <- closeCocoa(r.window, l)
		}
		clear(loops[len(live):])
		loops = live
	}
}
