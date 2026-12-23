package goi

import (
	"fmt"
	"image"
	"math"
	"reflect"

	"golang.org/x/image/draw"
)

// ImageFit controls how an image fits a rectangle. All modes center the image.
type ImageFit uint8

const (
	ImageContain ImageFit = iota // Show the entire image, preserving aspect ratio.
	ImageCover                   // Fill the rectangle, cropping excess equally on both sides.
	ImageStretch                 // Fill the rectangle without preserving aspect ratio.
)

// Paint describes a fill for Background, Panel or DrawPaint.
type Paint struct {
	kind     paintKind
	from, to Color
	src      image.Image
	fit      ImageFit
}

type paintKind uint8

const (
	solidPaint paintKind = iota + 1
	linearPaint
	radialPaint
	imagePaint
)

// Solid fills a rectangle with a single color.
func Solid(c Color) Paint { return Paint{kind: solidPaint, from: c} }

// LinearGradient blends from top to bottom.
func LinearGradient(top, bottom Color) Paint { return Paint{kind: linearPaint, from: top, to: bottom} }

// RadialGradient blends from the center to an ellipse touching all four sides.
func RadialGradient(center, edge Color) Paint {
	return Paint{kind: radialPaint, from: center, to: edge}
}

// ImageBackground defaults to ImageCover. Reuse the same immutable image across frames.
func ImageBackground(src image.Image, fit ...ImageFit) Paint {
	mode := ImageCover
	if len(fit) > 0 {
		mode = fit[0]
	}
	return Paint{kind: imagePaint, src: src, fit: mode}
}

// Background paints the window content without advancing layout. Call it on
// the root UI before widgets. The background stays fixed as the window scrolls.
func (u *UI) Background(p Paint) {
	u.BackgroundCanvas(func(_ *Renderer, b Rect) error { return u.DrawPaint(p, b) })
}

// BackgroundCanvas is the custom drawing form of Background.
func (u *UI) BackgroundCanvas(draw func(*Renderer, Rect) error) {
	if u.valid() {
		u.canvas(Rect{W: u.Width, H: u.Height}, draw)
	}
}

// Image reserves a row and draws src with bilinear filtering, defaulting to ImageContain.
// Decode once outside the frame callback. To change pixels, supply a new image.
func (u *UI) Image(src image.Image, height float32, fit ...ImageFit) {
	u.StyledImage(src, height, ImageOptions{Fit: option(fit)})
}

// ImageRatio reserves the available width at a width/height aspect ratio
// (e.g. 2.0/3 for a portrait poster), even while src is nil. Invalid ratios
// reserve no space. Fit defaults to ImageContain.
func (u *UI) ImageRatio(src image.Image, ratio float32, fit ...ImageFit) {
	if ratio > 0 && ratio <= math.MaxFloat32 {
		if h := u.AvailableWidth() / ratio; h > 0 && h <= math.MaxFloat32 {
			u.Image(src, h, fit...)
		}
	}
}

// ImageNearest draws a row like Image but keeps pixel art sharp when scaled.
func (u *UI) ImageNearest(src image.Image, height float32, fit ...ImageFit) {
	u.StyledImage(src, height, ImageOptions{Fit: option(fit), Filter: ImageFilterNearest})
}

// ImageFilter selects how StyledImage samples raster images.
type ImageFilter uint8

const (
	ImageFilterLinear  ImageFilter = iota // Bilinear interpolation (default).
	ImageFilterNearest                    // Select the nearest source pixel.
)

type ImageOptions struct {
	Fit                 ImageFit
	Radius, BorderWidth float32
	Tint, BorderColor   Color
	Filter              ImageFilter
}

// StyledImage is the decorated form of Image. The border follows the fitted
// image, including a contained image with unused space on either side.
func (u *UI) StyledImage(src image.Image, height float32, o ImageOptions) {
	b := u.next(max(0, height))
	if src == nil || src.Bounds().Empty() || b.W <= 0 || b.H <= 0 {
		return
	}
	u.canvas(b, func(_ *Renderer, b Rect) error {
		if o.Filter == ImageFilterNearest {
			return u.drawTintedImage(nearestSource(src), b, o)
		}
		return u.drawLinear(src, b, o, nil)
	})
	if o.BorderWidth > 0 && o.BorderColor.A > 0 {
		fitted, _ := fitSource(b, src, o.Fit)
		u.border(fitted, o.Radius, o.BorderWidth, o.BorderColor)
	}
}

func nearestSource(src image.Image) image.Image {
	if separateNearestTexture {
		switch src.(type) {
		case *DynamicImage, *SVGImage:
		default:
			return nearestImage{src}
		}
	}
	return src
}

func (u *UI) drawTintedImage(src image.Image, b Rect, o ImageOptions) error {
	p := ImageBackground(src, o.Fit)
	p.from = o.Tint
	return u.drawPaint(p, b, o.Radius)
}

// DrawImage draws within the current canvas clip without advancing layout.
// Bounds use window coordinates. The default fit is ImageContain.
func (u *UI) DrawImage(src image.Image, b Rect, fit ...ImageFit) error {
	mode := ImageContain
	if len(fit) > 0 {
		mode = fit[0]
	}
	return u.DrawPaint(ImageBackground(src, mode), b)
}

// DrawImageLinear draws a bilinearly filtered image under the current clip.
// The default fit is ImageContain. CPU previews are reused in draw order.
func (u *UI) DrawImageLinear(src image.Image, b Rect, fit ...ImageFit) error {
	if !u.canDraw() {
		return fmt.Errorf("goi: expired UI")
	}
	return u.drawLinear(src, b, ImageOptions{Fit: option(fit)}, nil)
}

func (u *UI) drawLinear(src image.Image, b Rect, o ImageOptions, preview *viewerPreview) error {
	if _, ok := src.(*SVGImage); ok {
		return u.drawTintedImage(src, b, o)
	}
	if src == nil || src.Bounds().Empty() || b.W <= 0 || b.H <= 0 {
		return nil
	}
	dst, uv := fitImage(b, src.Bounds().Size(), o.Fit)
	visible := intersectRect(dst, Rect{W: u.windowWidth, H: u.Height})
	if u.drawing != nil {
		visible = intersectRect(visible, u.canvasClip)
	}
	if visible.W <= 0 || visible.H <= 0 {
		return nil
	}
	// The GPU linear batch draws untinted rectangles. For decorated images
	// apply the regular paint geometry to a cached, filtered preview.
	if o.Radius <= 0 && o.Tint == (Color{}) {
		if ok, err := u.drawLinearGPU(src, dst, uv, visible); ok {
			if preview != nil {
				*preview = viewerPreview{}
			}
			return err
		}
		// Scroll by moving the already filtered image. The canvas clip trims
		// partly visible rows without invalidating the rest of the thumbnail.
		scrollable := u.view != nil || u.window != nil && u.window.limit > 0
		if preview == nil && scrollable && uv == (Rect{W: 1, H: 1}) {
			if thumb := u.font.thumbnail(src, dst, u.Scale()); thumb != nil {
				dst.X, dst.Y = u.SnapToPixel(dst.X), u.SnapToPixel(dst.Y)
				dst.W, dst.H = u.SnapToPixel(dst.W), u.SnapToPixel(dst.H)
				return u.drawTintedImage(thumb, dst, ImageOptions{Fit: ImageStretch})
			}
		}
	}
	if o.Radius > 0 {
		// Keep the corners on the fitted image when scrolling under a clip.
		visible = dst
	}
	if preview == nil {
		// Each canvas draw needs its own snapshot until presentation.
		// render also checks source, transform, size and dynamic version.
		c := u.font
		if c.previewCount == len(c.previews) {
			c.previews = append(c.previews, viewerPreview{})
		}
		preview = &c.previews[c.previewCount]
		c.previewCount++
	}
	// Reconstruct the uncropped rectangle for ImageCover, then resample
	// only the visible destination in physical pixels.
	dst.W /= uv.W
	dst.H /= uv.H
	dst.X -= uv.X * dst.W
	dst.Y -= uv.Y * dst.H
	pixels, rect := preview.render(src, dst, visible, u.Scale())
	o.Fit = ImageStretch
	return u.drawTintedImage(pixels, rect, o)
}

type thumbnailKey struct {
	src  image.Image
	size image.Point
}

// Keep at most 16 MiB of scaled pixels across frames. Oversized images,
// mutable sources and custom image types keep the clipped preview path.
func (c *textCache) thumbnail(src image.Image, dst Rect, scale float32) *image.NRGBA {
	switch src.(type) {
	case *image.NRGBA, *image.RGBA, *image.YCbCr, *image.Gray:
	default:
		return nil
	}
	w, h := int(math.Round(float64(dst.W*scale))), int(math.Round(float64(dst.H*scale)))
	if w <= 0 || h <= 0 || w > 2048 || h > 2048 || w*h > 512<<10 {
		return nil
	}
	key := thumbnailKey{src, image.Pt(w, h)}
	if cached := c.thumbnails[key]; cached != nil {
		return cached
	}
	if c.thumbPixels+w*h > 4<<20 || len(c.thumbnails) >= 512 {
		return nil
	}
	p := image.NewNRGBA(image.Rect(0, 0, w, h))
	var out draw.Image = p
	// x/image has specialized RGBA destination loops. Opaque pixels have
	// the same representation in the straight-alpha image atlas.
	if src.(interface{ Opaque() bool }).Opaque() {
		out = &image.RGBA{Pix: p.Pix, Stride: p.Stride, Rect: p.Rect}
	}
	draw.ApproxBiLinear.Scale(out, p.Rect, src, src.Bounds(), draw.Src, nil)
	if c.thumbnails == nil {
		c.thumbnails = make(map[thumbnailKey]*image.NRGBA)
	}
	c.thumbnails[key] = p
	c.thumbPixels += w * h
	return p
}

type cachedImage struct {
	texture *Texture
	version uint64
	used    bool
}

// Keep nearest-neighbor previews separate from ordinary SDL image textures.
// Dynamic images already use nearest sampling on all renderers.
type nearestImage struct{ image.Image }

func (c *textCache) endImages() {
	clear(c.paths[c.pathCount:])
	c.paths = c.paths[:c.pathCount]
	c.pathCount = 0
	clear(c.previews[c.previewCount:])
	c.previews = c.previews[:c.previewCount]
	c.previewCount = 0
	for src, entry := range c.images {
		if !entry.used {
			entry.texture.Destroy()
			delete(c.images, src)
		}
		entry.used = false
	}
	for key, thumb := range c.thumbnails {
		if c.images[thumb] == nil {
			c.thumbPixels -= key.size.X * key.size.Y
			delete(c.thumbnails, key)
		}
	}
	for key, img := range c.svgs {
		if c.images[img] == nil {
			delete(c.svgs, key)
		}
	}
	for _, t := range c.transient {
		t.Destroy()
	}
	c.transient = nil
}

// ImageTexture borrows a texture for RenderGeometry in the current frame.
// Use normalized UVs in [0,1]. Do not destroy, modify or retain the texture.
func (u *UI) ImageTexture(src image.Image) (*Texture, error) {
	if !u.canDraw() {
		return nil, fmt.Errorf("goi: expired UI")
	}
	if src == nil || src.Bounds().Empty() {
		return nil, fmt.Errorf("goi: empty image")
	}
	c := u.font
	pixels, keySource := src, src
	if region, ok := src.(imageRegion); ok {
		keySource = region.Image
		base := region.Image
		if d, ok := base.(*DynamicImage); ok {
			base = d.src
		}
		switch p := base.(type) {
		case *image.NRGBA:
			pixels = p.SubImage(region.bounds)
		case *image.YCbCr:
			pixels = p.SubImage(region.bounds)
		case *image.Gray:
			pixels = p.SubImage(region.bounds)
		}
	}
	nearest, forceNearest := src.(nearestImage)
	if forceNearest {
		pixels = nearest.Image
		keySource = nearest.Image
	}
	// Only the embedded image can make either wrapper unhashable. Pointers
	// are always safe; custom values may contain unhashable interface fields.
	v := reflect.ValueOf(keySource)
	if v.Kind() != reflect.Pointer && !v.Comparable() {
		t, err := placeImage(u.r, pixels, nil, image.Rectangle{}, forceNearest)
		if err == nil {
			c.transient = append(c.transient, t)
		}
		return t, err
	}
	entry := c.images[src]
	if entry == nil {
		if c.images == nil {
			c.images = make(map[image.Image]*cachedImage)
		}
		entry = &cachedImage{}
		c.images[src] = entry
	}
	if !entry.used {
		var dirty image.Rectangle
		dynamic, ok := src.(*DynamicImage)
		if ok {
			pixels = dynamic.src
			if dynamic.version != entry.version {
				dirty = dynamic.dirty
				if dirty.Empty() {
					dirty = src.Bounds()
				}
			}
		}
		t, err := placeImage(u.r, pixels, entry.texture, dirty, ok || forceNearest)
		if err != nil {
			if entry.texture != nil {
				entry.texture.Destroy()
			}
			delete(c.images, src)
			return nil, err
		}
		if ok {
			entry.version = dynamic.version
			dynamic.dirty = image.Rectangle{}
		}
		entry.texture, entry.used = t, true
	}
	return entry.texture, nil
}

// A region is a cache key as well as an image. Keep the original source
// identity even when SubImage would return a new pointer on every frame.
type imageRegion struct {
	image.Image
	bounds  image.Rectangle
	version uint64
}

func (r imageRegion) Bounds() image.Rectangle { return r.bounds }

// fitImage returns the destination and the visible portion of the source
// in normalized coordinates. Cropping UVs preserves the caller's clip.
func fitImage(b Rect, size image.Point, mode ImageFit) (Rect, Rect) {
	return fitRatio(b, float32(size.X)*b.H/(float32(size.Y)*b.W), mode)
}

func fitSource(b Rect, src image.Image, mode ImageFit) (Rect, Rect) {
	if svg, ok := src.(*SVGImage); ok {
		return svg.icon.fit(b, mode)
	}
	return fitImage(b, src.Bounds().Size(), mode)
}

func fitRatio(b Rect, ratio float32, mode ImageFit) (Rect, Rect) {
	uv := Rect{W: 1, H: 1}
	switch mode {
	case ImageCover:
		if ratio > 1 {
			uv.W = 1 / ratio
		} else {
			uv.H = ratio
		}
		uv.X, uv.Y = (1-uv.W)/2, (1-uv.H)/2
	case ImageContain:
		w, h := b.W*min(1, ratio), b.H*min(1, 1/ratio)
		b.X, b.Y, b.W, b.H = b.X+(b.W-w)/2, b.Y+(b.H-h)/2, w, h
	}
	return b, uv
}

func floatColor(c Color) FloatColor {
	return FloatColor{R: float32(c.R) / 255, G: float32(c.G) / 255, B: float32(c.B) / 255, A: float32(c.A) / 255}
}

// DrawPaint fills window-relative bounds under the current canvas clip.
// Supply an optional corner radius in logical units.
func (u *UI) DrawPaint(p Paint, b Rect, radius ...float32) error {
	if !u.canDraw() {
		return fmt.Errorf("goi: expired UI")
	}
	var r float32
	if len(radius) > 0 {
		r = radius[0]
	}
	return u.drawPaint(p, b, r)
}

func (u *UI) drawPaint(p Paint, b Rect, r float32) error {
	if b.W <= 0 || b.H <= 0 || p.kind == 0 {
		return nil
	}
	var texture *Texture
	var uv Rect
	if p.kind == imagePaint {
		if p.src == nil || p.src.Bounds().Empty() {
			return nil
		}
		var err error
		b, uv = fitSource(b, p.src, p.fit)
		if svg, ok := p.src.(*SVGImage); ok {
			p.src, err = u.svgPixels(svg.icon, b.W/uv.W, b.H/uv.H, Color{A: 255})
			if err != nil {
				return err
			}
		}
		texture, err = u.ImageTexture(p.src)
		if err != nil {
			return err
		}
	}
	r = max(0, min(r, b.W/2, b.H/2))
	if p.kind == radialPaint {
		return u.radial(b, r, p)
	}
	from, to := floatColor(p.from), floatColor(p.to)
	vertex := func(pos Point) Vertex {
		v := Vertex{Position: pos, Color: from}
		switch p.kind {
		case linearPaint:
			t := (pos.Y - b.Y) / b.H
			v.Color = FloatColor{R: from.R + t*(to.R-from.R), G: from.G + t*(to.G-from.G), B: from.B + t*(to.B-from.B), A: from.A + t*(to.A-from.A)}
		case imagePaint:
			v.Color = floatColor(colorOr(p.from, Color{R: 255, G: 255, B: 255, A: 255}))
			v.TexCoord = Point{X: min(1, max(0, uv.X+uv.W*(pos.X-b.X)/b.W)), Y: min(1, max(0, uv.Y+uv.H*(pos.Y-b.Y)/b.H))}
		}
		return v
	}
	if r == 0 {
		v := []Vertex{vertex(Point{X: b.X, Y: b.Y}), vertex(Point{X: b.X + b.W, Y: b.Y}), vertex(Point{X: b.X + b.W, Y: b.Y + b.H}), vertex(Point{X: b.X, Y: b.Y + b.H})}
		return u.r.RenderGeometry(texture, v, []int32{0, 1, 2, 0, 2, 3})
	}
	var v [21]Vertex
	for i, pos := range roundedPoints(b, r) {
		v[i] = vertex(pos)
	}
	return u.r.RenderGeometry(texture, v[:], fanIndices[:])
}

// Project the perimeter onto the ellipse. The inner fan interpolates the
// gradient; the strip outside it holds the edge color through the corners.
func (u *UI) radial(b Rect, r float32, p Paint) error {
	points := roundedPoints(b, r)
	center, edge := points[0], floatColor(p.to)
	v := []Vertex{{Position: center, Color: floatColor(p.from)}}
	add := func(pos Point) {
		x, y := pos.X-center.X, pos.Y-center.Y
		d := max(1, float32(math.Hypot(float64(2*x/b.W), float64(2*y/b.H))))
		v = append(v, Vertex{Position: Point{X: center.X + x/d, Y: center.Y + y/d}, Color: edge}, Vertex{Position: pos, Color: edge})
	}
	for i, a := range points[1:] {
		if r > 0 || i%5 == 4 {
			add(a)
		}
		if i%5 == 4 {
			z := points[(i+1)%20+1]
			for j := 1; j < 16; j++ {
				t := float32(j) / 16
				add(Point{X: a.X + t*(z.X-a.X), Y: a.Y + t*(z.Y-a.Y)})
			}
		}
	}
	var indices []int32
	for i := int32(1); i < int32(len(v)); i += 2 {
		j := (i+1)%int32(len(v)-1) + 1
		indices = append(indices, 0, i, j, i, i+1, j+1, i, j+1, j)
	}
	return u.r.RenderGeometry(nil, v, indices)
}
