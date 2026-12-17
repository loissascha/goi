//go:build (goiwayland || goix11) && !sdl3

package linuxui

import (
	"testing"
	"time"
)

func TestFramePacing(t *testing.T) {
	last := time.Now()
	for _, fallback := range []time.Duration{0, time.Second / 60} {
		var p Pacer
		o := Options{}
		check := func(want time.Duration) {
			t.Helper()
			if got := p.Next(last, &o, fallback).Sub(last); got != want {
				t.Fatalf("quiet=%d: got %v, want %v", p.quiet, got, want)
			}
		}
		for range 2 {
			for range 7 {
				p.Presented(false)
				check(fallback)
			}
			p.Presented(true)
		}
		for range 8 {
			p.Presented(false)
		}
		check(100 * time.Millisecond)
		p.Wake()
		check(fallback)
		o.FrameInterval = 8 * time.Millisecond
		for range 20 {
			p.Presented(false)
		}
		check(o.FrameInterval)
		o.IdleInterval = time.Second
		p.Wake()
		check(o.FrameInterval)
		p.Presented(false)
		check(o.IdleInterval)
	}
}
