//go:build !sdl3

package goi

import (
	"fmt"
	"testing"

	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/software"
)

// Keep the logical workload identical at 1x and 2x. Include the frame
// callback and text/layout work, but not compositor waits or presentation.
func BenchmarkSoftwareFrame(b *testing.B) {
	benchmarkFrames(b, func(_ *testing.B, r *Renderer) { software.Rasterize(&r.commands.Frame) }, true)
}

func benchmarkFrames(b *testing.B, render func(*testing.B, *Renderer), animate bool) {
	for _, scale := range []int{1, 2} {
		b.Run(fmt.Sprintf("%dp", 1080*scale), func(b *testing.B) {
			cache, err := newTextCache(nil)
			if err != nil {
				b.Fatal(err)
			}
			defer cache.close()
			ids := make([]string, 20)
			for i := range ids {
				ids[i] = fmt.Sprintf("Project %02d   /   Review changes and update the release notes", i)
			}
			var progress float32
			s := windowState{theme: Dark(), cache: cache, frame: func(u *UI) {
				u.Label("Projects")
				u.Progress(progress)
				for _, id := range ids {
					u.Button(id, id)
				}
			}}
			r := &Renderer{}
			r.commands.ResetAtlas()
			frame := func() {
				r.commands.Begin(1920*scale, 1080*scale, float32(scale))
				if _, _, err := s.draw(r, 1920, 1080, float32(scale)); err != nil {
					b.Fatal(err)
				}
				render(b, r)
			}
			frame()
			b.ReportAllocs()
			for b.Loop() {
				if animate {
					progress += .01
				}
				if progress > 1 {
					progress = 0
				}
				frame()
			}
		})
	}
}

func benchmarkIncrementalFrame(b *testing.B) {
	var history render.History
	draw := func(_ *testing.B, r *Renderer) { software.Redraw(&r.commands.Frame, &history) }
	b.Run("progress", func(b *testing.B) { benchmarkFrames(b, draw, true) })
	b.Run("unchanged", func(b *testing.B) { benchmarkFrames(b, draw, false) })
}
