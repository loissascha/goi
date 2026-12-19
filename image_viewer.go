package goi

import (
	"image"
	"image/color"
	"math"
	"reflect"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// ImageView holds pan in logical units relative to center and zoom in
// logical units per source pixel. A zero value follows the available size.
type ImageView struct {
	Zoom float32
	Pan  Point
}

type ImageViewerOptions struct {
	Smooth           bool // CPU-resample the visible image with bilinear interpolation.
	MinZoom, MaxZoom float32
	Background       Color
	Overlay          func(*UI, ImageViewResult) error
}

// Resample only the visible region, independently of the atlas sampler.
// The previous target owns this cache, so hiding the viewer releases it.
type viewerPreview struct {
	source  image.Image
	version uint64
	matrix  f64.Aff3
	pixels  *image.NRGBA
	image   *DynamicImage
}

func (v *viewerPreview) render(src image.Image, dst, clip Rect, scale float32) (image.Image, Rect) {
	round := func(x float32) int { return int(math.Round(float64(x * scale))) }
	x, y := round(clip.X), round(clip.Y)
	w, h := round(clip.X+clip.W)-x, round(clip.Y+clip.H)-y
	if w <= 0 || h <= 0 || w > 8192 || h > 8192 {
		return nil, Rect{}
	}
	var version uint64
	if d, ok := src.(*DynamicImage); ok {
		version = d.version
	}
	b := src.Bounds()
	sx, sy := float64(dst.W*scale)/float64(b.Dx()), float64(dst.H*scale)/float64(b.Dy())
	m := f64.Aff3{sx, 0, float64(dst.X*scale) - float64(x) - sx*float64(b.Min.X), 0, sy, float64(dst.Y*scale) - float64(y) - sy*float64(b.Min.Y)}
	if v.pixels == nil || v.pixels.Rect.Size() != image.Pt(w, h) {
		v.pixels = image.NewNRGBA(image.Rect(0, 0, w, h))
		v.image = NewDynamicImage(v.pixels)
		v.source = nil
	}
	if !reflect.ValueOf(src).Comparable() || v.source != src || version != v.version || m != v.matrix {
		v.source, v.version, v.matrix = src, version, m
		if d, ok := src.(*DynamicImage); ok {
			src = d.src
		}
		clear(v.pixels.Pix)
		draw.ApproxBiLinear.Transform(v.pixels, m, src, b, draw.Src, nil)
		v.image.MarkDirty()
	}
	return v.image, Rect{X: float32(x) / scale, Y: float32(y) / scale, W: float32(w) / scale, H: float32(h) / scale}
}

type ImageViewResult struct {
	Viewport, Image Rect // Window coordinates, before clipping.
	Zoom            float32
	Inside          bool
	Pixel           image.Point // Source coordinates, including Bounds().Min.
	Color           Color
	Pointer         Pointer
}

func (v *ImageView) zoomAt(p Point, old, next float32) {
	v.Pan.X = p.X - (p.X-v.Pan.X)*next/old
	v.Pan.Y = p.Y - (p.Y-v.Pan.Y)*next/old
	v.Zoom = next
}

// ImageViewer fits, pans and zooms an image. Drag to pan,
// wheel to zoom around the pointer and press Home to fit. The overlay runs
// under the same clip as the image and does not participate in layout.
func (u *UI) ImageViewer(id string, src image.Image, height float32, view *ImageView, options ...ImageViewerOptions) ImageViewResult {
	o := option(options)
	b := u.next(max(0, height))
	key := u.widgetID(id)
	events := u.control(key, b, false)
	cursor := CursorGrab
	if u.input.capture == key {
		cursor = CursorGrabbing
	}
	u.configurePointer(id, CanvasOptions{Cursor: cursor, CaptureWheel: true, Samples: true})
	p := u.State(id).Pointer
	out := ImageViewResult{Viewport: b, Pointer: p}
	u.fill(b, colorOr(o.Background, u.Theme.Surface))
	if src == nil || src.Bounds().Empty() || b.W <= 0 || b.H <= 0 {
		return out
	}
	size := src.Bounds().Size()
	w, h := float32(size.X), float32(size.Y)
	fit := min(b.W/w, b.H/h)
	lo := positive(o.MinZoom, min(fit, 1.0/64))
	hi := max(lo, positive(o.MaxZoom, max(fit, 64)))
	clamp := func(z float32) float32 { return min(hi, max(lo, z)) }
	zoom := clamp(positive(view.Zoom, fit))
	if view.Zoom > 0 {
		view.Zoom = zoom
	}
	for _, s := range p.Samples() {
		switch s.Kind {
		case PointerMove:
			if s.Buttons&(LeftButton|MiddleButton) != 0 {
				view.Pan.X += s.DeltaX
				view.Pan.Y += s.DeltaY
			}
		case PointerWheel:
			if s.WheelY != 0 {
				next := clamp(zoom * float32(math.Exp2(float64(-s.WheelY/180))))
				view.zoomAt(Point{X: s.X - b.W/2, Y: s.Y - b.H/2}, zoom, next)
				zoom = next
			}
			view.Pan.X -= s.WheelX
		}
	}
	for _, e := range events {
		switch e.key {
		case keyHome:
			*view = ImageView{}
			zoom = clamp(fit)
		case keyEnter:
			*view = ImageView{Zoom: clamp(1 / u.Scale())}
			zoom = view.Zoom
		case keyLeft:
			view.Pan.X -= 24
		case keyRight:
			view.Pan.X += 24
		case keyUp:
			view.Pan.Y -= 24
		case keyDown:
			view.Pan.Y += 24
		}
	}
	// Keep at least a sliver of the source reachable after a large drag.
	constrain := func(delta, extent, span float32) float32 {
		limit := (extent+span)/2 - min(16, extent, span)
		return max(-limit, min(limit, delta))
	}
	view.Pan.X = constrain(view.Pan.X, w*zoom, b.W)
	view.Pan.Y = constrain(view.Pan.Y, h*zoom, b.H)
	out.Zoom = zoom
	dst := Rect{X: b.X + (b.W-w*zoom)/2 + view.Pan.X, Y: b.Y + (b.H-h*zoom)/2 + view.Pan.Y, W: w * zoom, H: h * zoom}
	out.Image = dst
	x, y := b.X+p.X, b.Y+p.Y
	if p.Hovered && contains(dst, x, y) {
		out.Inside = true
		out.Pixel = src.Bounds().Min.Add(image.Pt(min(size.X-1, int((x-dst.X)/zoom)), min(size.Y-1, int((y-dst.Y)/zoom))))
		out.Color = color.NRGBAModel.Convert(src.At(out.Pixel.X, out.Pixel.Y)).(Color)
	}
	var preview *viewerPreview
	if o.Smooth {
		if old := u.input.customTarget(key); old != nil {
			preview = old.preview
		}
		if preview == nil {
			preview = new(viewerPreview)
		}
		if n := len(u.targets); n > 0 && u.targets[n-1].id == key {
			u.targets[n-1].preview = preview
		}
	} else if _, ok := src.(*DynamicImage); !ok && separateNearestTexture {
		src = nearestImage{src}
	}
	body := *u
	body.finished = true
	body.canvas(b, func(_ *Renderer, _ Rect) error {
		if preview != nil {
			visible := intersectRect(intersectRect(dst, body.canvasClip), Rect{W: body.windowWidth, H: body.Height})
			src, dst = preview.render(src, dst, visible, body.Scale())
		}
		if err := body.DrawImage(src, dst, ImageStretch); err != nil {
			return err
		}
		if o.Overlay != nil {
			return o.Overlay(&body, out)
		}
		return nil
	})
	u.focusMark(key, b)
	return out
}
