//go:build sdl3

package goi

import (
	"fmt"
	"image"
	"image/draw"

	"github.com/loissascha/goi/internal/platform"
)

func placeImage(r *Renderer, src image.Image, t *Texture) (*Texture, error) {
	if t != nil {
		return t, nil
	}
	b := src.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 || b.Dx() > 8192 || b.Dy() > 8192 {
		return nil, fmt.Errorf("goi: unsupported image dimensions %dx%d", b.Dx(), b.Dy())
	}
	pixels := image.NewNRGBA(b)
	draw.Draw(pixels, b, src, b.Min, draw.Src)
	return platform.NewGlyphTexture(r, b.Dx(), b.Dy(), pixels.Pix)
}

type Renderer = platform.Renderer
type Texture = platform.Texture
type Vertex = platform.Vertex
type Point = platform.Point
type FloatColor = platform.FloatColor
type Rect = platform.Rect
type clipRect = platform.ClipRect

func newGlyphTexture(r *Renderer, w, h int, pixels []byte) (*Texture, error) {
	return platform.NewGlyphTexture(r, w, h, pixels)
}

func Vulkan(r *Renderer) (VulkanContext, bool) {
	ctx, ok := platform.Vulkan(r)
	return VulkanContext(ctx), ok
}

func run(o Options, s *windowState) error {
	return platform.Run(s.backendConfig(o), o.Library, s.draw, func(r *Renderer) {
		s.cache.close()
		if o.OnClose != nil {
			o.OnClose(r)
		}
	})
}
