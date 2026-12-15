//go:build sdl3

package goi

import "github.com/loissascha/goi/internal/platform"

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
