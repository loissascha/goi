//go:build !sdl3

package main

import (
	"github.com/loissascha/goi"
	"testing"
	"time"
)

func TestDashboard(t *testing.T) {
	d := newDashboard()
	h, err := goi.NewHeadless(goi.HeadlessOptions{Width: 1060, Height: 760}, d.frame)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	for i := range len(modes) + 4 {
		d.tab = max(0, min(i-2, 2))
		d.mode = max(0, i-4)
		h.Advance(time.Second)
		if _, err = h.Draw(); err != nil {
			t.Fatal(err)
		}
	}
}
