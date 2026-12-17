//go:build (goiwayland || goix11) && !sdl3

package linuxui

import "time"

// Pacer adds an idle deadline to the platform's existing presentation gates.
// A few duplicate frames are common in animations, so wait before backing off.
type Pacer struct{ quiet int }

const idleGrace = 8

func (p *Pacer) Wake() { p.quiet = 0 }

func (p *Pacer) Presented(changed bool) {
	if changed {
		p.Wake()
	} else if p.quiet < idleGrace {
		p.quiet++
	}
}

func (p Pacer) Next(last time.Time, o *Options, fallback time.Duration) time.Time {
	if last.IsZero() {
		return last
	}
	delay := o.FrameInterval
	if delay <= 0 {
		delay = fallback
	}
	switch {
	case p.quiet > 0 && o.IdleInterval > 0:
		delay = max(delay, o.IdleInterval)
	case p.quiet >= idleGrace && o.IdleInterval == 0 && o.FrameInterval <= 0:
		delay = max(delay, 100*time.Millisecond)
	}
	return last.Add(delay)
}
