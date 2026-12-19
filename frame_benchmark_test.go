//go:build !sdl3

package goi

import (
	"fmt"
	"testing"
)

func TestFrameTargetReuse(t *testing.T) {
	count := 600
	s, draw := widgetFrames(t, func(u *UI) {
		for i := range count {
			u.Button(fmt.Sprint(i), "Test")
		}
	})
	first := &s.targets[0]
	draw()
	if first == &s.targets[0] || first.id != "" {
		t.Fatal("previous targets retained or overwritten during layout")
	}
	draw()
	if first != &s.targets[0] {
		t.Fatal("did not reuse alternate buffer")
	}
	s.focus = "599"
	count = 1
	draw()
	draw()
	draw()
	if len(s.targets) != 1 || s.focus != "" || cap(s.spareTargets) > 256 || cap(s.targets) > 256 {
		t.Fatal("stale targets or oversized buffers", len(s.targets), s.focus, cap(s.spareTargets), cap(s.targets))
	}
}

// Measure warm frame construction, including text and input registration,
// independently of presentation and rasterization.
func BenchmarkBuildFrame(b *testing.B) {
	for _, count := range []int{20, 200} {
		b.Run(fmt.Sprintf("%dButtons", count), func(b *testing.B) {
			ids := make([]string, count)
			for j := range ids {
				ids[j] = fmt.Sprintf("Command %d", j)
			}
			cache, err := newTextCache(nil)
			if err != nil {
				b.Fatal(err)
			}
			defer cache.close()
			s := windowState{cache: cache, theme: Dark(), frame: func(u *UI) {
				for _, id := range ids {
					u.Button(id, id)
				}
			}}
			r := &Renderer{}
			r.commands.ResetAtlas()
			frame := func() {
				r.commands.Begin(1200, 1080, 1)
				if _, _, err := s.draw(r, 1200, 1080, 1); err != nil {
					b.Fatal(err)
				}
			}
			for range 3 {
				frame()
			}
			b.ReportAllocs()
			for b.Loop() {
				frame()
			}
		})
	}
}
