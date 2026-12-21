package goi

import (
	"sync"
	"time"
)

// Waker may be retained by workers. It becomes inert when the window closes.
type Waker struct{ state *redrawState }

type redrawState struct {
	mu       sync.Mutex
	app      *App
	timer    *time.Timer
	deadline time.Time
}

func (s *redrawState) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.app = nil
	if s.timer != nil {
		s.timer.Stop()
	}
}

func (s *redrawState) signal() {
	if a := s.app; a != nil {
		a.mu.Lock()
		a.signalLocked()
		a.mu.Unlock()
	}
}

// RequestRedraw wakes the window loop. Publish worker results before calling.
func (w Waker) RequestRedraw() {
	if s := w.state; s != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.signal()
	}
}

func (u *UI) Waker() Waker {
	// A Panel may defer a canvas until its layout handle has expired.
	if u.canDraw() && u.window != nil {
		return Waker{u.window.redraw}
	}
	return Waker{}
}

func (u *UI) RequestRedraw()                     { u.Waker().RequestRedraw() }
func (u *UI) RequestRedrawAfter(d time.Duration) { u.RequestRedrawAt(u.Now().Add(d)) }

func (i *input) now() time.Time {
	if i != nil && i.clock != nil {
		return *i.clock
	}
	return time.Now()
}

// Now returns the window clock. Headless frames use a manually advanced clock.
func (u *UI) Now() time.Time { return u.input.now() }

// RequestRedrawAt wakes the loop at the earliest requested deadline. Reissue
// outstanding deadlines each frame. Normal rendering and pacing still apply.
func (u *UI) RequestRedrawAt(at time.Time) {
	s := u.Waker().state
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.app == nil || s.timer != nil && !at.Before(s.deadline) {
		return
	}
	if s.timer != nil {
		s.timer.Stop()
	}
	s.deadline = at
	s.timer = time.AfterFunc(time.Until(at), func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.timer != nil && s.deadline.Equal(at) {
			s.timer = nil
			s.signal()
		}
	})
}
