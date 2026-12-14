//go:build goicocoa && !sdl3

package goi

import (
	"testing"
	"time"
)

func BenchmarkCocoaFrame(b *testing.B) { benchmarkIncrementalFrame(b) }

func TestCocoaIdleWake(t *testing.T) {
	c := newCocoaClock(Options{})
	for range 12 {
		c.begin(c.next, false, false)
		c.unchanged()
	}
	if !c.next.After(c.earliest) {
		t.Fatal("static window did not idle")
	}
	now := c.earliest.Add(time.Millisecond)
	if !c.begin(now, true, false) {
		t.Fatal("input waited for idle deadline")
	}
	c.unchanged()
	if c.next != c.earliest {
		t.Fatal("input did not restore active rate")
	}
	c = newCocoaClock(Options{FrameInterval: 20 * time.Millisecond, IdleInterval: time.Second})
	c.begin(now, false, false)
	c.unchanged()
	if c.next.Sub(now) != time.Second || c.begin(now.Add(time.Millisecond), true, false) || c.next.Sub(now) != 20*time.Millisecond {
		t.Fatal("explicit active/idle intervals ignored")
	}
}
