//go:build !android && !sdl3 && !gogpu && (goiwayland || !goix11)

package wayland

import (
	"encoding/binary"
	"time"

	"golang.org/x/sys/unix"
)

// An eventfd wakes ppoll even if a hidden surface never gets another frame.
// Only wake runs outside the window goroutine. Writes coalesce in the kernel.
type appSource struct {
	fd       int
	c        *client
	dispatch func() bool
	requests chan clipboardRequest
}

func (s *appSource) wake() {
	var buf [8]byte
	binary.NativeEndian.PutUint64(buf[:], 1)
	for {
		if _, err := unix.Write(s.fd, buf[:]); err != unix.EINTR {
			return
		}
	}
}

func (s *appSource) interest() (unix.PollFd, time.Time) {
	return unix.PollFd{Fd: int32(s.fd), Events: unix.POLLIN}, time.Time{}
}

func (s *appSource) dispatchReady(_ int16, _ time.Time) error {
	var buf [8]byte
	if _, err := unix.Read(s.fd, buf[:]); err != nil {
		if err == unix.EINTR || err == unix.EAGAIN {
			return nil
		}
		return err
	}
	if s.dispatch() {
		s.c.closed = true
		return nil
	}
	s.serviceClipboard()
	// Resume active pacing for application changes without bypassing frame gates.
	s.c.pacer.Wake()
	return nil
}

// An eventSource can change its interests on every turn, e.g. a keyboard
// repeat deadline or a readable clipboard pipe. A negative fd disables I/O;
// a zero deadline disables the timer. The source owns its descriptors.
// Both methods run on the window loop and must never block.
type eventSource interface {
	interest() (unix.PollFd, time.Time)
	dispatchReady(revents int16, now time.Time) error
}

type watchSet struct {
	sources   []eventSource
	polls     []unix.PollFd
	deadlines []time.Time
}

func newWatchSet(sources []eventSource) watchSet {
	return watchSet{sources: sources, polls: make([]unix.PollFd, len(sources)), deadlines: make([]time.Time, len(sources))}
}

func (w watchSet) service(conn *wire, deadline time.Time) error {
	for i, source := range w.sources {
		p, at := source.interest()
		w.polls[i], w.deadlines[i] = p, at
		if !at.IsZero() && (deadline.IsZero() || at.Before(deadline)) {
			deadline = at
		}
	}
	if err := conn.wait(deadline, w.polls...); err != nil {
		return err
	}
	if len(w.sources) == 0 {
		return nil
	}
	now := time.Now()
	for i, source := range w.sources {
		at := w.deadlines[i]
		if w.polls[i].Revents != 0 || (!at.IsZero() && !now.Before(at)) {
			if err := source.dispatchReady(w.polls[i].Revents, now); err != nil {
				return err
			}
		}
	}
	return nil
}
