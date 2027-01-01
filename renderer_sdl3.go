//go:build sdl3

package goi

import (
	"fmt"
	"image"
	"image/draw"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/loissascha/goi/internal/platform"
)

const separateNearestTexture = true

func (u *UI) drawLinearGPU(image.Image, Rect, Rect, Rect) (bool, error) { return false, nil }

func placeImage(r *Renderer, src image.Image, t *Texture, dirty image.Rectangle, nearest bool) (*Texture, error) {
	if t != nil && dirty.Empty() {
		return t, nil
	}
	b := src.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 || b.Dx() > 8192 || b.Dy() > 8192 {
		return nil, fmt.Errorf("goi: unsupported image dimensions %dx%d", b.Dx(), b.Dy())
	}
	region := b
	if t != nil {
		region = dirty
	}
	pixels, ok := src.(*image.NRGBA)
	if !ok {
		pixels = image.NewNRGBA(region)
		draw.Draw(pixels, region, src, region.Min, draw.Src)
	}
	data := pixels.Pix[pixels.PixOffset(region.Min.X, region.Min.Y):]
	if t != nil {
		sub := region.Sub(b.Min)
		rect := sdl.Rect{X: int32(sub.Min.X), Y: int32(sub.Min.Y), W: int32(sub.Dx()), H: int32(sub.Dy())}
		return t, t.Update(&rect, data, int32(pixels.Stride))
	}
	if pixels.Stride != 4*b.Dx() {
		packed := image.NewNRGBA(b)
		draw.Draw(packed, b, pixels, b.Min, draw.Src)
		data = packed.Pix
	}
	t, err := platform.NewGlyphTexture(r, b.Dx(), b.Dy(), data)
	if err == nil && nearest {
		if err = t.SetScaleMode(sdl.SCALEMODE_NEAREST); err != nil {
			t.Destroy()
			return nil, err
		}
	}
	return t, err
}

type Renderer = platform.Renderer
type Texture = platform.Texture
type Vertex = platform.Vertex
type Point = platform.Point
type FloatColor = platform.FloatColor
type Rect = platform.Rect
type clipRect = platform.ClipRect

func setCanvasClip(r *Renderer, b Rect) error { return r.SetClipRect(renderClip(b)) }

func newGlyphTexture(r *Renderer, w, h int, pixels []byte) (*Texture, error) {
	return platform.NewGlyphTexture(r, w, h, pixels)
}

func Vulkan(r *Renderer) (VulkanContext, bool) {
	ctx, ok := platform.Vulkan(r)
	return VulkanContext(ctx), ok
}

func (*windowState) clearSurface(*Renderer) {}

func run(o Options, s *windowState) error {
	var setWake func(func())
	if o.OnDemand {
		setWake = s.redraw.app.setWake
	}
	return platform.Run(s.backendConfig(o), o.Library, setWake, s.draw, func(r *Renderer) {
		s.cache.close()
		if o.OnClose != nil {
			o.OnClose(r)
		}
	})
}
