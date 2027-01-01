package goi

import (
	"image"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

type glyph struct {
	color   *image.NRGBA
	texture *Texture
	bounds  image.Rectangle
	advance fixed.Int26_6
}

type textCache struct {
	source       *fontSource
	layout       *shapeCache
	families     map[*Typeface]*textCache
	sizes        map[int]*textCache
	used         bool
	font         *opentype.Font
	stack        *fontStack
	face         font.Face
	size         int
	glyphs       map[rune]glyph
	glyphPixels  []byte
	icons        map[iconKey]*Texture
	svgs         map[svgKey]*image.RGBA
	images       map[image.Image]*cachedImage
	thumbnails   map[thumbnailKey]*image.NRGBA
	thumbPixels  int
	previews     []viewerPreview
	previewCount int
	paths        []pathRaster
	pathCount    int
	transient    []*Texture
}

func newTextCache(data []byte) (*textCache, error) {
	if data == nil {
		data = goregular.TTF
	}
	f, err := opentype.Parse(data)
	return &textCache{font: f, source: &fontSource{data: data}}, err
}

func (c *textCache) close() {
	if c.layout != nil {
		c.layout.close()
		c.layout = nil
	}
	for _, family := range c.families {
		family.close()
	}
	c.families = nil
	for _, face := range c.sizes {
		face.close()
	}
	c.sizes = nil
	for _, entry := range c.images {
		entry.texture.Destroy()
	}
	c.images = nil
	c.thumbnails, c.thumbPixels = nil, 0
	c.previews, c.previewCount = nil, 0
	c.paths, c.pathCount = nil, 0
	c.endImages()
	for _, t := range c.icons {
		t.Destroy()
	}
	c.icons = nil
	for _, g := range c.glyphs {
		if g.texture != nil {
			g.texture.Destroy()
		}
	}
	if c.face != nil {
		c.face.Close()
		c.face = nil
	}
	c.glyphs = nil
	c.glyphPixels = nil
}

// Keep separate glyph maps for sizes used together, including deferred panel
// draws. Images and icons remain on the window's primary cache.
func (u *UI) typeface() *textCache {
	c := u.font
	if c == nil || u.Theme.FontSize <= 0 {
		return c
	}
	pixels := max(1, int(math.Round(float64(u.Theme.FontSize*u.scale))))
	if f := u.Theme.Typeface; f != nil && f.font != nil {
		if c.families == nil {
			c.families = make(map[*Typeface]*textCache)
		}
		if c.families[f] == nil {
			c.families[f] = &textCache{font: f.font, source: f.source, stack: f.stack}
		}
		c = c.families[f]
	}
	if pixels == c.size {
		return c
	}
	face := c.sizes[pixels]
	if face == nil {
		face = &textCache{font: c.font, source: c.source, stack: c.stack}
		if err := face.resize(float32(pixels)); err != nil {
			u.check(err)
			return c
		}
		if c.sizes == nil {
			c.sizes = make(map[int]*textCache)
		}
		c.sizes[pixels] = face
	}
	face.used = true
	return face
}

func (c *textCache) endSizes() {
	for f, family := range c.families {
		family.endSizes()
		if len(family.sizes) == 0 {
			delete(c.families, f)
		}
	}
	for size, face := range c.sizes {
		if !face.used {
			face.close()
			delete(c.sizes, size)
		}
		face.used = false
	}
}

func (c *textCache) resize(size float32) error {
	pixels := max(1, int(math.Round(float64(size))))
	if c.size == pixels && c.face != nil {
		return nil
	}
	c.close()
	var err error
	opts := &opentype.FaceOptions{Size: float64(pixels), DPI: 72, Hinting: font.HintingFull}
	if c.stack == nil {
		c.face, err = opentype.NewFace(c.font, opts)
	} else {
		c.face, err = c.stack.open(opts)
	}
	c.size = pixels
	if err == nil && platformFont != nil {
		c.face = platformFont(c.face, pixels)
	}
	c.glyphs = make(map[rune]glyph)
	return err
}

func (c *textCache) glyph(r *Renderer, ch rune) (glyph, error) {
	if g, ok := c.glyphs[ch]; ok {
		return g, nil
	}
	b, mask, origin, adv, _ := c.face.Glyph(fixed.Point26_6{}, ch)
	g := glyph{bounds: b, advance: adv}
	if rgba, ok := mask.(*image.NRGBA); ok && rgba != nil {
		g.color = rgba
		c.glyphs[ch] = g
		return g, nil
	}
	if !b.Empty() && mask != nil {
		w, h := b.Dx(), b.Dy()
		// Both backends copy the pixels during newGlyphTexture. Reuse the
		// staging buffer within a face, without retaining oversize glyphs.
		n := 4 * w * h
		pixels := c.glyphPixels
		if cap(pixels) < n {
			pixels = make([]byte, n)
			if n <= 64<<10 {
				c.glyphPixels = pixels
			}
		}
		pixels = pixels[:n]
		fillGlyphPixels(pixels, mask, origin, w, h)
		t, err := newGlyphTexture(r, w, h, pixels)
		if err != nil {
			return glyph{}, err
		}
		g.texture = t
	}
	c.glyphs[ch] = g
	return g, nil
}

func fillGlyphPixels(pixels []byte, mask image.Image, origin image.Point, w, h int) {
	area := image.Rect(0, 0, w, h).Add(origin)
	if alpha, ok := mask.(*image.Alpha); ok && area.In(alpha.Rect) {
		for y := 0; y < h; y++ {
			start := alpha.PixOffset(origin.X, origin.Y+y)
			for x, a := range alpha.Pix[start : start+w] {
				n := 4 * (y*w + x)
				pixels[n], pixels[n+1], pixels[n+2], pixels[n+3] = 255, 255, 255, a
			}
		}
		return
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			_, _, _, a := mask.At(origin.X+x, origin.Y+y).RGBA()
			n := 4 * (y*w + x)
			pixels[n], pixels[n+1], pixels[n+2], pixels[n+3] = 255, 255, 255, uint8(a>>8)
		}
	}
}

func (c *textCache) width(s string, scale float32) float32 {
	if l := c.shaped(s); l != nil {
		return l.width / scale
	}
	return float32(font.MeasureString(c.face, s)) / (64 * scale)
}

func renderClip(b Rect) *clipRect {
	return &clipRect{X: int32(b.X), Y: int32(b.Y), W: int32(math.Ceil(float64(b.W))), H: int32(math.Ceil(float64(b.H)))}
}

func drawMask(r *Renderer, t *Texture, dst Rect, col Color) error {
	if err := t.SetColorMod(col.R, col.G, col.B); err != nil {
		return err
	}
	if err := t.SetAlphaMod(col.A); err != nil {
		return err
	}
	return r.RenderTexture(t, nil, &dst)
}

func (c *textCache) draw(r *Renderer, b, visible Rect, s string, col Color, scale, offset float32) error {
	return c.drawSpans(r, b, visible, s, col, scale, offset, 0, nil)
}

func (c *textCache) drawSpans(r *Renderer, b, visible Rect, s string, col Color, scale, offset float32, start int, spans []TextSpan) error {
	return c.drawLine(r, b, visible, s, col, scale, offset, start, spans, c.shaped(s))
}

func (c *textCache) drawLine(r *Renderer, b, visible Rect, s string, col Color, scale, offset float32, start int, spans []TextSpan, l *shapedLine) error {
	if s == "" {
		return nil
	}
	if err := r.SetClipRect(renderClip(visible)); err != nil {
		return err
	}
	defer r.SetClipRect(nil)
	metrics := c.face.Metrics()
	baseline := b.Y + b.H/2 + float32(metrics.Ascent-metrics.Descent)/(128*scale)
	x := b.X - offset
	if l != nil {
		return c.drawLayout(r, l, b, x, baseline, scale, col, start, spans)
	}
	var prev rune
	for at, ch := range s {
		if prev != 0 {
			x += float32(c.face.Kern(prev, ch)) / (64 * scale)
		}
		if x > b.X+b.W {
			break
		}
		g, err := c.glyph(r, ch)
		if err != nil {
			return err
		}
		dst := Rect{X: x + float32(g.bounds.Min.X)/scale, Y: baseline + float32(g.bounds.Min.Y)/scale, W: float32(g.bounds.Dx()) / scale, H: float32(g.bounds.Dy()) / scale}
		ink := col
		for len(spans) > 0 && spans[0].End <= start+at {
			spans = spans[1:]
		}
		if len(spans) > 0 && spans[0].Start <= start+at {
			ink = colorOr(spans[0].Text, col)
		}
		if g.color != nil && dst.X+dst.W > b.X {
			texture, err := placeImage(r, g.color, nil, image.Rectangle{}, false)
			if err != nil {
				return err
			}
			if err := drawMask(r, texture, dst, Color{R: 255, G: 255, B: 255, A: ink.A}); err != nil {
				return err
			}
		} else if g.texture != nil && dst.X+dst.W > b.X {
			if err := drawMask(r, g.texture, dst, ink); err != nil {
				return err
			}
		}
		x += float32(g.advance) / (64 * scale)
		prev = ch
	}
	return nil
}

// Installed by platforms with a system font fallback at package initialization.
var platformFont func(font.Face, int) font.Face
