//go:build !ios && !sdl3 && !gogpu

package cocoa

import "time"

type Clock struct {
	OnDemand       bool
	interval, idle time.Duration
	earliest, next time.Time
	quiet, grace   int
	explicit       bool
}

func NewClock(interval, idle time.Duration) Clock {
	c := Clock{interval: interval, idle: idle, next: time.Now(), explicit: interval > 0}
	if !c.explicit {
		c.interval = time.Second / 60
		// Avoid reducing the rate of animations which occasionally
		// produce identical frames. An explicit cadence always wins.
		if c.idle == 0 {
			c.idle = 100 * time.Millisecond
			c.grace = 8
		}
	}
	return c
}

func (c *Clock) Begin(now time.Time, input, nativeFrame bool) bool {
	if input {
		c.quiet = 0
	}
	if now.Before(c.earliest) && (!nativeFrame || c.explicit) {
		c.next = c.earliest
		return false
	}
	c.earliest = now.Add(c.interval)
	c.next = c.earliest
	return true
}

func (c *Clock) Unchanged() {
	if c.OnDemand {
		c.quiet++
		if c.quiet >= 2 {
			c.next = time.Time{}
		}
		return
	}
	if c.quiet < c.grace {
		c.quiet++
		return
	}
	if c.idle > c.interval {
		c.next = c.earliest.Add(c.idle - c.interval)
	}
}

func (c *Clock) Changed() { c.quiet = 0 }

type Loop struct {
	Window   *Window
	Clock    Clock
	Dispatch func() bool
	Draw     func(Frame) (bool, error)
	Closed   bool
	Err      error
	deadline time.Time
}

// StepWindows waits once for the earliest frame or any AppKit event.
// Only expose live-resize entry points while the native pump owns the stack.
func StepWindows(loops []*Loop) {
	defer pool()()
	var until time.Time
	for _, l := range loops {
		c := &l.Clock
		if c.next.IsZero() {
			c.quiet = 0
		}
		l.deadline = l.Window.prepare(c.next, c.next == c.earliest)
		if !l.deadline.IsZero() && (until.IsZero() || l.deadline.Before(until)) {
			until = l.deadline
		}
		l.Window.draw = l.Draw
	}
	pump(until)
	for _, l := range loops {
		l.Window.draw = nil
	}
	for _, l := range loops {
		l.Closed, l.Err = l.Window.finish(l.deadline, l.Dispatch, l.Draw, len(loops) == 1)
	}
}
