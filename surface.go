package goi

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
)

// Surface is a fixed-size offscreen image in pixel coordinates. Create it
// with NewSurface. Finish edits before the first UI draw using it each frame.
type Surface struct {
	pixels *image.NRGBA
	view   *DynamicImage
}

// NewSurface allocates a transparent surface, up to 8192 pixels on either
// axis and 16,777,216 pixels total. It does not require an open window.
func NewSurface(width, height int) (*Surface, error) {
	if width <= 0 || height <= 0 || width > 8192 || height > 8192 || width*height > 16<<20 {
		return nil, fmt.Errorf("goi: unsupported surface size %dx%d", width, height)
	}
	p := image.NewNRGBA(image.Rect(0, 0, width, height))
	return &Surface{pixels: p, view: NewDynamicImage(p)}, nil
}

// Image returns a live, reusable image. Changes are marked automatically.
func (s *Surface) Image() *DynamicImage { return s.view }

// Clear replaces every pixel, including alpha.
func (s *Surface) Clear(c Color) {
	p := s.pixels.Pix
	p[0], p[1], p[2], p[3] = c.R, c.G, c.B, c.A
	for n := 4; n < len(p); n *= 2 {
		copy(p[n:], p[:n])
	}
	s.view.MarkDirty()
}

// FillPath fills a path in surface pixels using the same winding as UI.FillPath.
func (s *Surface) FillPath(p *Path, c Color, t ...Transform) error {
	return s.drawPath(p, c, 0, option(t))
}

// StrokePath strokes a path with round joins and caps. Width is in surface
// pixels after transformation.
func (s *Surface) StrokePath(p *Path, c Color, width float32, t ...Transform) error {
	if width <= 0 {
		return nil
	}
	return s.drawPath(p, c, width, option(t))
}

func (s *Surface) drawPath(p *Path, c Color, width float32, t Transform) error {
	if p == nil || len(p.ops) < 2 || c.A == 0 {
		return nil
	}
	style := pathStyle{transform: t, scale: 1, width: width, color: c}
	b, err := style.bounds(p, Rect{W: float32(s.pixels.Rect.Dx()), H: float32(s.pixels.Rect.Dy())})
	if err != nil || b.Empty() {
		return err
	}
	r := pathRaster{style: style, ops: p.ops, bounds: b}
	return s.Composite(image.NewUniform(c), b.Min, 1, CompositeOptions{Mask: r.coverage()})
}

// BlendMode selects how source and destination colors mix where they overlap.
type BlendMode uint8

const (
	BlendNormal BlendMode = iota // source over destination
	BlendMultiply
	BlendScreen
	BlendOverlay
	BlendDarken
	BlendLighten
	BlendDifference
	BlendErase // remove destination alpha using the effective source alpha
)

// CompositeOptions defaults to normal source-over and no mask.
type CompositeOptions struct {
	Mode BlendMode
	// Mask alpha multiplies source alpha. The two images' top-left pixels
	// align, and pixels outside the mask are transparent.
	Mask image.Image
}

// Composite places the source's top-left pixel at the given destination
// point, clipping to the surface. Opacity ranges from zero to one.
// Colors blend in encoded RGB with straight alpha.
// The surface's own Image may be used as the source or mask.
func (s *Surface) Composite(src image.Image, at image.Point, opacity float32, options ...CompositeOptions) error {
	o := option(options)
	if !(opacity >= 0 && opacity <= 1) || o.Mode > BlendErase {
		return fmt.Errorf("goi: invalid composite opacity or blend mode")
	}
	if src == nil || opacity == 0 {
		return nil
	}
	size := src.Bounds().Size()
	if o.Mask != nil {
		m := o.Mask.Bounds().Size()
		size.X, size.Y = min(size.X, m.X), min(size.Y, m.Y)
	}
	if size.X <= 0 || size.Y <= 0 || at.X >= s.pixels.Rect.Max.X || at.Y >= s.pixels.Rect.Max.Y || at.X <= -size.X || at.Y <= -size.Y {
		return nil
	}
	b := image.Rectangle{Min: at, Max: at.Add(size)}.Intersect(s.pixels.Rect)
	offset := b.Min.Sub(at)
	from := s.layer(src, offset, b.Size())
	var mask layerPixels
	if o.Mask != nil {
		mask = s.layer(o.Mask, offset, b.Size())
	}
	for y := range b.Dy() {
		row := s.pixels.Pix[s.pixels.PixOffset(b.Min.X, b.Min.Y+y):]
		for x := range b.Dx() {
			a := opacity
			if o.Mask != nil {
				a *= float32(mask.at(x, y).A) / 255
				if a == 0 {
					continue
				}
			}
			c := from.at(x, y)
			compositePixel(row[4*x:4*x+4], c, a*float32(c.A)/255, o.Mode)
		}
	}
	s.view.MarkDirtyRect(b)
	return nil
}

// Read common layer formats directly. For other formats and overlapping
// self-copies, snapshot only the clipped input before touching the destination.
type layerPixels struct {
	rgba  *image.NRGBA
	alpha *image.Alpha
	solid Color
	start image.Point
}

func (s *Surface) layer(src image.Image, offset, size image.Point) layerPixels {
	if d, ok := src.(*DynamicImage); ok {
		src = d.src
	}
	p := layerPixels{start: src.Bounds().Min.Add(offset)}
	switch v := src.(type) {
	case *image.NRGBA:
		if v != s.pixels {
			p.rgba = v
			return p
		}
	case *image.Alpha:
		p.alpha = v
		return p
	case *image.Uniform:
		p.solid = color.NRGBAModel.Convert(v.C).(Color)
		return p
	}
	p.rgba = image.NewNRGBA(image.Rectangle{Max: size})
	draw.Draw(p.rgba, p.rgba.Rect, src, p.start, draw.Src)
	p.start = image.Point{}
	return p
}

func (p *layerPixels) at(x, y int) Color {
	x += p.start.X
	y += p.start.Y
	if p.rgba != nil {
		return p.rgba.NRGBAAt(x, y)
	}
	if p.alpha != nil {
		return Color{R: 255, G: 255, B: 255, A: p.alpha.AlphaAt(x, y).A}
	}
	return p.solid
}

func compositePixel(dst []byte, src Color, a float32, mode BlendMode) {
	if a == 0 {
		return
	}
	if mode == BlendErase {
		dst[3] = uint8(float32(dst[3])*(1-a) + .5)
		return
	}
	if dst[3] == 0 || (mode == BlendNormal && a == 1) {
		dst[0], dst[1], dst[2], dst[3] = src.R, src.G, src.B, uint8(a*255+.5)
		return
	}
	// Source-over in three regions: source alone, destination alone and
	// their intersection. Only the intersection uses the blend function.
	d := float32(dst[3]) / 255
	out := a + d*(1-a)
	overlap, source, back := a*d/out, a*(1-d)/out, d*(1-a)/out
	for i, v := range [...]uint8{src.R, src.G, src.B} {
		x, y := float32(v), float32(dst[i])
		mix := x
		switch mode {
		case BlendMultiply:
			mix = x * y / 255
		case BlendScreen:
			mix = 255 - (255-x)*(255-y)/255
		case BlendOverlay:
			if y < 128 {
				mix = 2 * x * y / 255
			} else {
				mix = 255 - 2*(255-x)*(255-y)/255
			}
		case BlendDarken:
			mix = min(x, y)
		case BlendLighten:
			mix = max(x, y)
		case BlendDifference:
			mix = max(x-y, y-x)
		}
		dst[i] = uint8(source*x + back*y + overlap*mix + .5)
	}
	dst[3] = uint8(out*255 + .5)
}
