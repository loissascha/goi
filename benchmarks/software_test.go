//go:build !sdl3

package benchmarks

import (
	"testing"

	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/software"
)

func BenchmarkSoftwareDamage(b *testing.B) {
	for _, mode := range []string{"unchanged", "cursor", "scroll", "translucent"} {
		b.Run(mode, func(b *testing.B) {
			var enc render.Encoder
			var history render.History
			enc.ResetAtlas()
			frame := func(step float32) int {
				enc.Begin(1280, 720, 1)
				var offset, cursor float32
				alpha := uint8(255)
				switch mode {
				case "cursor":
					cursor = step
				case "translucent":
					alpha = 128
					fallthrough
				case "scroll":
					offset = step
				}
				for i := range 40 * 24 {
					enc.SetDrawColor(byte(i), 120, 200, alpha)
					enc.RenderFillRect(&render.Rect{X: float32(i%40) * 32, Y: float32(i/40)*30 - offset, W: 30, H: 28})
				}
				enc.SetDrawColor(255, 255, 255, 255)
				enc.RenderFillRect(&render.Rect{X: 100 + cursor, Y: 40, W: 2, H: 20})
				r := software.Redraw(&enc.Frame, &history)
				return r.Dx() * r.Dy()
			}
			frame(0)
			frame(5)
			var step float32
			var pixels int64
			b.ReportAllocs()
			for b.Loop() {
				pixels += int64(frame(step))
				step = 5 - step
			}
			b.ReportMetric(float64(pixels)/float64(b.N), "dirty-pixels/op")
		})
	}
}
