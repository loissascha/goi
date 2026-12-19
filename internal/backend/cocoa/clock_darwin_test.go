//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"testing"
	"time"
)

func TestCocoaIdleWake(t *testing.T) {
	c := NewClock(0, 0)
	for range 12 {
		c.Begin(c.next, false, false)
		c.Unchanged()
	}
	if !c.next.After(c.earliest) {
		t.Fatal("static window did not idle")
	}
	now := c.earliest.Add(time.Millisecond)
	if !c.Begin(now, true, false) {
		t.Fatal("input waited for idle deadline")
	}
	c.Unchanged()
	if c.next != c.earliest {
		t.Fatal("input did not restore active rate")
	}
	c = NewClock(20*time.Millisecond, time.Second)
	c.Begin(now, false, false)
	c.Unchanged()
	if c.next.Sub(now) != time.Second || c.Begin(now.Add(time.Millisecond), true, false) || c.next.Sub(now) != 20*time.Millisecond {
		t.Fatal("explicit active/idle intervals ignored")
	}
}

func TestOnDemandClock(t *testing.T) {
	c := NewClock(0, time.Hour)
	c.OnDemand = true
	for range 2 {
		c.Begin(c.next, false, false)
		c.Unchanged()
	}
	if !c.next.IsZero() {
		t.Fatal("still drawing")
	}
	if !c.Begin(c.earliest, true, false) {
		t.Fatal("missed input")
	}
	c.Unchanged()
	if c.next.IsZero() {
		t.Fatal("missed follow-up frame")
	}
}
