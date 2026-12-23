//go:build !sdl3

package benchmarks

import (
	"bytes"
	"image"
	"image/jpeg"
	"testing"

	"github.com/loissascha/goi/internal/render"
)

func BenchmarkPosterDecode(b *testing.B) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, Poster(0), nil); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := jpeg.Decode(bytes.NewReader(buf.Bytes())); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPosterAtlas(b *testing.B) {
	for _, mode := range []string{"stable", "scroll", "reverse", "jpeg"} {
		b.Run(mode, func(b *testing.B) {
			var enc render.Encoder
			enc.ResetAtlas()
			enc.Frame.MaxTexture = 8192
			enc.Frame.AtlasRegions = make([]image.Rectangle, 0, 16)
			var posters [36]image.Image
			var slots [36]image.Rectangle
			for i := range posters {
				posters[i] = Poster(i)
				if mode == "jpeg" {
					posters[i] = image.NewYCbCr(posters[i].Bounds(), image.YCbCrSubsampleRatio420)
				}
			}
			frame := func(first int) {
				enc.Begin(1800, 1200, 1)
				var next [36]image.Rectangle
				for i := range 18 {
					id := (first + i) % len(posters)
					slot, err := enc.PlaceImage(posters[id], slots[id], image.Rectangle{})
					if err != nil {
						b.Fatal(err)
					}
					next[id] = slot
				}
				slots = next
				enc.Frame.AtlasDirty = false
			}
			frame(0)
			version := enc.Frame.ImageVersion
			first := 0
			b.ReportAllocs()
			for b.Loop() {
				switch mode {
				case "scroll", "jpeg":
					first = (first + 6) % len(posters)
				case "reverse":
					first = 6 - first
				}
				frame(first)
			}
			b.ReportMetric(float64(enc.Frame.ImageVersion-version)/float64(b.N), "images/op")
		})
	}
}
