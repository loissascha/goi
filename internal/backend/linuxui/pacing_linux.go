//go:build !android && !sdl3 && !gogpu

package linuxui

import "time"

// Pacer adds an idle deadline to the platform's existing presentation gates.
// A few duplicate frames are common in animations, so wait before backing off.
type Pacer struct{ quiet int }

const idleGrace = 8

// Allow a follow-up draw for state changed after a widget was declared.
func (p Pacer) Sleeping(o *Options) bool { return o.OnDemand && p.quiet >= 2 }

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
	case o.OnDemand:
		// Keep active cadence until the event loop can sleep.
	case p.quiet > 0 && o.IdleInterval > 0:
		delay = max(delay, o.IdleInterval)
	case p.quiet >= idleGrace && o.IdleInterval == 0 && o.FrameInterval <= 0:
		delay = max(delay, 100*time.Millisecond)
	}
	return last.Add(delay)
}
