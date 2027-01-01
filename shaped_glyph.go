package goi

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"math"
	"sort"

	gt "github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"golang.org/x/image/vector"
)

// Shaping can substitute glyphs that have no corresponding Unicode rune.
// Rasterize the selected glyph ID directly, in the same pixel coordinates
// used by the shaper, then use the regular renderer texture path.
func (c *textCache) shapedGlyph(r *Renderer, key glyphKey) (glyph, error) {
	if g, ok := c.layout.glyphs[key]; ok {
		return g, nil
	}
	f := key.face
	ext, ok := f.GlyphExtents(key.id)
	if !ok {
		return glyph{}, nil
	}
	scale := float32(c.size) / float32(f.Upem())
	floor := func(v float32) int { return int(math.Floor(float64(v * scale))) }
	ceil := func(v float32) int { return int(math.Ceil(float64(v * scale))) }
	b := image.Rect(floor(ext.XBearing), floor(-ext.YBearing), ceil(ext.XBearing+ext.Width), ceil(-ext.YBearing-ext.Height))
	if b.Empty() || b.Dx() > 4096 || b.Dy() > 4096 {
		return glyph{}, nil
	}
	g := glyph{bounds: b}
	if bitmap, ok := f.GlyphDataBitmap(key.id); ok && bitmap.Format == gt.PNG {
		cfg, err := png.DecodeConfig(bytes.NewReader(bitmap.Data))
		if err != nil || cfg.Width > 4096 || cfg.Height > 4096 {
			return glyph{}, nil
		}
		img, err := png.Decode(bytes.NewReader(bitmap.Data))
		if err != nil {
			return glyph{}, nil
		}
		g.color = image.NewNRGBA(img.Bounds())
		draw.Draw(g.color, img.Bounds(), img, image.Point{}, draw.Src)
	} else if outline, ok := f.GlyphDataOutline(key.id); ok {
		w, h := b.Dx(), b.Dy()
		z := vector.NewRasterizer(w, h)
		for _, seg := range outline.Segments {
			p := seg.Args
			for i := range p {
				p[i].X = p[i].X*scale - float32(b.Min.X)
				p[i].Y = -p[i].Y*scale - float32(b.Min.Y)
			}
			switch seg.Op {
			case ot.SegmentOpMoveTo:
				z.MoveTo(p[0].X, p[0].Y)
			case ot.SegmentOpLineTo:
				z.LineTo(p[0].X, p[0].Y)
			case ot.SegmentOpQuadTo:
				z.QuadTo(p[0].X, p[0].Y, p[1].X, p[1].Y)
			case ot.SegmentOpCubeTo:
				z.CubeTo(p[0].X, p[0].Y, p[1].X, p[1].Y, p[2].X, p[2].Y)
			}
		}
		mask := image.NewAlpha(image.Rect(0, 0, w, h))
		z.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
		pixels := make([]byte, w*h*4)
		fillGlyphPixels(pixels, mask, image.Point{}, w, h)
		t, err := newGlyphTexture(r, w, h, pixels)
		if err != nil {
			return glyph{}, err
		}
		g.texture = t
	}
	cost := 4 * b.Dx() * b.Dy()
	if g.color != nil {
		cost = len(g.color.Pix)
	}
	if len(c.layout.glyphs) >= 2048 || c.layout.rasterBytes+cost > 16<<20 {
		c.layout.close()
		clear(c.layout.glyphs)
		c.layout.rasterBytes = 0
	}
	c.layout.rasterBytes += cost
	c.layout.glyphs[key] = g
	return g, nil
}

func (c *textCache) drawLayout(r *Renderer, l *shapedLine, b Rect, x, baseline, scale float32, col Color, start int, spans []TextSpan) error {
	for _, p := range l.glyphs {
		if x+p.x/scale > b.X+b.W+float32(c.size)*2/scale || x+p.x/scale < b.X-float32(c.size)*4/scale {
			continue
		}
		var g glyph
		var err error
		if p.native != 0 {
			g, err = c.glyph(r, p.native)
		} else {
			g, err = c.shapedGlyph(r, p.key)
		}
		if err != nil {
			return err
		}
		dst := Rect{X: x + (p.x+float32(g.bounds.Min.X))/scale, Y: baseline + (p.y+float32(g.bounds.Min.Y))/scale, W: float32(g.bounds.Dx()) / scale, H: float32(g.bounds.Dy()) / scale}
		if dst.X+dst.W <= b.X {
			continue
		}
		ink := col
		if len(spans) > 0 {
			at := start + p.at
			j := sort.Search(len(spans), func(i int) bool { return spans[i].End > at })
			if j < len(spans) && spans[j].Start <= at {
				ink = colorOr(spans[j].Text, col)
			}
		}
		t := g.texture
		if g.color != nil {
			t, err = placeImage(r, g.color, nil, image.Rectangle{}, false)
			if err != nil {
				return err
			}
			ink = Color{R: 255, G: 255, B: 255, A: ink.A}
		}
		if t != nil {
			if err := drawMask(r, t, dst, ink); err != nil {
				return err
			}
		}
	}
	return nil
}
