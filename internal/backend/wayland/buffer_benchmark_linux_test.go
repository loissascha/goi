//go:build !android && !sdl3 && !gogpu && (goiwayland || !goix11)

package wayland

import (
	"fmt"
	"image"
	"testing"
)

func BenchmarkCopyPixels(b *testing.B) {
	for _, scale := range []int{1, 2} {
		for _, format := range []string{"ARGB", "ABGR"} {
			b.Run(fmt.Sprintf("%dp/%s", 1080*scale, format), func(b *testing.B) {
				w, h := 1920*scale, 1080*scale
				src := image.NewRGBA(image.Rect(0, 0, w, h))
				for i := range src.Pix {
					src.Pix[i] = byte(i)
				}
				dst := buffer{width: w, height: h, data: make([]byte, len(src.Pix)), rgba: format == "ABGR"}
				b.SetBytes(int64(len(src.Pix)))
				b.ReportAllocs()
				for b.Loop() {
					dst.copyPixels(src)
				}
			})
		}
	}
}
