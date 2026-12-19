package main

import (
	"slices"
	"testing"
	"time"
)

func TestAbsoluteDeadlines(t *testing.T) {
	start := time.Now()
	p := probe{deadline: start}
	p.observe(start.Add(2*period + time.Millisecond))
	p.observe(start.Add(4 * period))
	p.observe(start.Add(5 * period))
	want := []time.Duration{2*period + time.Millisecond, period, 0}
	if !slices.Equal(p.animation, want) || p.skipped != 3 || !p.deadline.Equal(start.Add(6*period)) {
		t.Fatalf("samples %v, skipped %d, next %s", p.animation, p.skipped, p.deadline.Sub(start))
	}
}
