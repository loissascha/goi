//go:build !android && !sdl3 && (goiwayland || !goix11)

package wayland

import (
	"time"
	"unicode"

	"golang.org/x/sys/unix"
)

type keyRepeat struct {
	client          *client
	code            uint32
	delay, interval time.Duration
	next            time.Time
}

func (r *keyRepeat) configure(rate, delay int32) {
	r.stop()
	r.interval = 0
	if rate > 0 && delay >= 0 {
		r.interval = time.Second / time.Duration(min(rate, 1000))
		r.delay = time.Duration(delay) * time.Millisecond
	}
}

func (r *keyRepeat) stop() {
	r.code = 0
	r.next = time.Time{}
}

func (r *keyRepeat) start(code uint32, e Event, now time.Time, repeatable bool) {
	if !repeatable {
		// Changing Shift while typing should not cancel the held letter.
		if e.Sym < 0xffe1 || e.Sym > 0xffee {
			r.stop()
		}
		return
	}
	r.stop()
	if r.interval == 0 || e.Ctrl {
		return
	}
	switch e.Sym {
	case 0xff08, 0xffff, 0xff51, 0xff53: // Backspace, Delete, Left, Right
	case 0xff52, 0xff54: // Up/Down in layer result lists
		if r.client == nil || r.client.discovery == nil {
			return
		}
	default:
		if !unicode.IsPrint(e.Rune) {
			return
		}
	}
	r.code, r.next = code, now.Add(r.delay)
}

func (r *keyRepeat) interest() (unix.PollFd, time.Time) {
	return unix.PollFd{Fd: -1}, r.next
}

func (r *keyRepeat) dispatchReady(_ int16, now time.Time) error {
	k := &r.client.keys
	if k.state == 0 || r.code == 0 {
		r.stop()
		return nil
	}
	e := k.event(r.code)
	if e.Ctrl {
		r.stop()
		return nil
	}
	e.Repeat = true
	// No catch-up bursts after a slow frame or while the surface is hidden.
	r.next = now.Add(r.interval)
	if len(r.client.frame.Events) >= 64 {
		return nil
	}
	return r.client.enqueue(e)
}
