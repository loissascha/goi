//go:build !sdl3

package goi

import (
	"image"
	"testing"
)

// Measure cache work and CPU atlas writes, excluding presentation.
func BenchmarkTextureCache(b *testing.B) {
	for _, mode := range []string{"stable", "crop", "pan", "replace"} {
		b.Run(mode, func(b *testing.B) {
			r := &Renderer{}
			r.commands.ResetAtlas()
			c := &textCache{}
			defer c.close()
			u := &UI{frameState: &frameState{r: r, font: c}}
			u.drawing = u
			var sources [2][32]image.Image
			for i := range sources[0] {
				p := image.NewNRGBA(image.Rect(0, 0, 40, 40))
				for j := range sources {
					var src image.Image = p
					switch mode {
					case "crop", "pan":
						src = imageRegion{Image: p, bounds: image.Rect(j, 2, j+32, 34)}
					case "replace":
						src = image.NewNRGBA(p.Rect)
					}
					sources[j][i] = src
				}
			}
			frame := func(index int) {
				r.commands.Begin(640, 480, 1)
				for _, src := range sources[index] {
					if _, err := u.ImageTexture(src); err != nil {
						b.Fatal(err)
					}
				}
				c.endImages()
			}
			frame(0)
			index := 0
			b.ReportAllocs()
			for b.Loop() {
				if mode == "pan" || mode == "replace" {
					index ^= 1
				}
				frame(index)
			}
		})
	}
}

func BenchmarkGlyphCache(b *testing.B) {
	for _, mode := range []string{"stable", "zoom"} {
		b.Run(mode, func(b *testing.B) {
			r := &Renderer{}
			r.commands.ResetAtlas()
			c, err := newTextCache(nil)
			if err != nil {
				b.Fatal(err)
			}
			defer c.close()
			frame := func(size float32) {
				if err := c.resize(size); err != nil {
					b.Fatal(err)
				}
				for ch := ' '; ch <= '~'; ch++ {
					if _, err := c.glyph(r, ch); err != nil {
						b.Fatal(err)
					}
				}
			}
			frame(24)
			frame(16)
			size := float32(16)
			b.ReportAllocs()
			for b.Loop() {
				if mode == "zoom" {
					size = 40 - size
				}
				frame(size)
			}
		})
	}
}
