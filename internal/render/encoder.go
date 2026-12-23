//go:build !sdl3

package render

import (
	"bytes"
	"fmt"
	"hash/maphash"
	"image"
	"image/draw"
	"math"
)

type Rect struct{ X, Y, W, H float32 }

type ClipRect struct{ X, Y, W, H int32 }

// Encoder records a display list. The frame and atlas storage survive Begin.
type Encoder struct {
	Frame      Frame
	Clip       image.Rectangle
	Scale      float32
	color      FloatColor
	atlas      glyphAtlas
	glyphSeed  maphash.Seed
	glyphSlots map[uint64]image.Rectangle
	images     glyphAtlas
	gaps       []image.Rectangle
	linear     image.Rectangle
}

func (r *Encoder) Begin(w, h int, scale float32) {
	r.Frame.Video = VideoFrame{}
	r.Frame.Bounds = image.Rect(0, 0, w, h)
	r.Clip = r.Frame.Bounds
	r.Scale = scale
	r.images = glyphAtlas{y: AtlasSize, bottom: AtlasSize}
	r.gaps = r.gaps[:0]
	r.Frame.Vertices = r.Frame.Vertices[:0]
	r.Frame.Batches = r.Frame.Batches[:0]
}

func (r *Encoder) SetClipRect(b *ClipRect) error {
	r.Clip = r.Frame.Bounds
	if b != nil {
		px := func(i int32) int { return int(math.Round(float64(float32(i) * r.Scale))) }
		r.Clip = r.Frame.Bounds.Intersect(image.Rect(px(b.X), px(b.Y), px(b.X+b.W), px(b.Y+b.H)))
	}
	return nil
}

func (r *Encoder) SetDrawColor(red, green, blue, alpha uint8) error {
	r.color = FloatColor{float32(red) / 255, float32(green) / 255, float32(blue) / 255, float32(alpha) / 255}
	return nil
}

func (r *Encoder) Clear() error {
	r.Frame.Vertices = r.Frame.Vertices[:0]
	r.Frame.Batches = r.Frame.Batches[:0]
	r.Frame.Background = r.color
	return nil
}

func (r *Encoder) RenderFillRect(b *Rect) error {
	return r.quad(*b, r.color, Rect{})
}

func (r *Encoder) quad(b Rect, c FloatColor, uv Rect) error {
	if r.Clip.Empty() {
		return nil
	}
	if uv.W == 0 {
		uv = Rect{X: 0.5 / AtlasSize, Y: 0.5 / AtlasSize}
	}
	x0, y0 := b.X*r.Scale, b.Y*r.Scale
	x1, y1 := (b.X+b.W)*r.Scale, (b.Y+b.H)*r.Scale
	a := Vertex{Point{x0, y0}, c, Point{uv.X, uv.Y}}
	bottom := Vertex{Point{x1, y1}, c, Point{uv.X + uv.W, uv.Y + uv.H}}
	r.Frame.Vertices = append(r.Frame.Vertices, a,
		Vertex{Point{x1, y0}, c, Point{uv.X + uv.W, uv.Y}}, bottom,
		a, bottom, Vertex{Point{x0, y1}, c, Point{uv.X, uv.Y + uv.H}})
	r.batch(6)
	return nil
}

// Geometry validates the complete index stream before committing a batch.
func (r *Encoder) Geometry(n int, indices []int32, textured bool, vertexAt func(int) Vertex) error {
	vertices := n
	if len(indices) > 0 {
		n = len(indices)
	}
	if n%3 != 0 {
		return fmt.Errorf("goi: incomplete triangle")
	}
	if n == 0 || r.Clip.Empty() {
		return nil
	}
	first := len(r.Frame.Vertices)
	for j := 0; j < n; j++ {
		i := j
		if len(indices) > 0 {
			i = int(indices[j])
		}
		if i < 0 || i >= vertices {
			r.Frame.Vertices = r.Frame.Vertices[:first]
			return fmt.Errorf("goi: vertex index %d out of bounds", i)
		}
		vertex := vertexAt(i)
		vertex.Position.X *= r.Scale
		vertex.Position.Y *= r.Scale
		if !textured {
			vertex.TexCoord = Point{0.5 / AtlasSize, 0.5 / AtlasSize}
		}
		r.Frame.Vertices = append(r.Frame.Vertices, vertex)
	}
	r.batch(n)
	return nil
}

// ClearVideo records a distinct transparent quad in paint order. Its geometry
// also accounts for the old and new holes in incremental damage tracking.
func (r *Encoder) ClearVideo(box image.Rectangle) {
	b := box.Intersect(r.Clip)
	if b.Empty() {
		return
	}
	a := Vertex{Position: Point{float32(b.Min.X), float32(b.Min.Y)}}
	c := Vertex{Position: Point{float32(b.Max.X), float32(b.Max.Y)}}
	right, left := a, c
	right.Position.X, left.Position.X = c.Position.X, a.Position.X
	r.Frame.Batches = append(r.Frame.Batches, Batch{Clear: true, Clip: b, First: len(r.Frame.Vertices), Count: 6})
	r.Frame.Vertices = append(r.Frame.Vertices, a, right, c, a, c, left)
}

func (r *Encoder) batch(n int) {
	if l := len(r.Frame.Batches); l > 0 && !r.Frame.Batches[l-1].Clear && r.Frame.Batches[l-1].Clip == r.Clip && r.Frame.Batches[l-1].Linear == r.linear {
		r.Frame.Batches[l-1].Count += n
	} else {
		r.Frame.Batches = append(r.Frame.Batches, Batch{Clip: r.Clip, Linear: r.linear, First: len(r.Frame.Vertices) - n, Count: n})
	}
}

// Glyphs share a texture. The top-left pixel is opaque white for solid fills.
type glyphAtlas struct{ x, y, bottom int }

func (r *Encoder) ResetAtlas() {
	a := &r.atlas
	r.glyphSeed = maphash.MakeSeed()
	clear(r.glyphSlots)
	r.Frame.Atlas = image.NewRGBA(image.Rect(0, 0, AtlasSize, AtlasSize))
	r.Frame.AtlasUpdate = image.Rectangle{}
	copy(r.Frame.Atlas.Pix, []byte{255, 255, 255, 255})
	a.x, a.y, a.bottom = 1, 2, 2
	r.Frame.AtlasDirty = true
}

func (r *Encoder) changedAtlas(area image.Rectangle) {
	if !r.Frame.AtlasDirty {
		r.Frame.AtlasUpdate = area
		r.Frame.AtlasRegions = r.Frame.AtlasRegions[:0]
	} else if !r.Frame.AtlasUpdate.Empty() {
		r.Frame.AtlasUpdate = r.Frame.AtlasUpdate.Union(area)
	}
	r.Frame.AtlasDirty = true
	regions := r.Frame.AtlasRegions
	if regions == nil || r.Frame.AtlasUpdate.Empty() {
		return
	}
	// Coalesce neighboring posters on the same shelf, without including
	// empty rows between glyphs and images. Bound the number of JS calls.
	if n := len(regions); n > 0 {
		last := regions[n-1]
		if n == cap(regions) || last.Min.Y == area.Min.Y && last.Max.Y == area.Max.Y && last.Max.X+1 == area.Min.X {
			regions[n-1] = last.Union(area)
			return
		}
	}
	r.Frame.AtlasRegions = append(regions, area)
}

func (r *Encoder) Glyph(w, h int, pixels []byte) (Rect, error) {
	// Font size and family caches can be released between frames, but
	// the atlas is append-only. Reuse an identical mask when it returns.
	key := maphash.Bytes(r.glyphSeed, pixels)
	if slot, ok := r.glyphSlots[key]; ok && slot.Dx() == w && slot.Dy() == h && r.sameGlyph(slot, pixels) {
		return Rect{float32(slot.Min.X) / AtlasSize, float32(slot.Min.Y) / AtlasSize, float32(w) / AtlasSize, float32(h) / AtlasSize}, nil
	}
	a := &r.atlas
	if a.x+w >= AtlasSize {
		a.x = 1
		a.y = a.bottom
	}
	if a.y+h >= AtlasSize || w >= AtlasSize-1 {
		return Rect{}, fmt.Errorf("goi: glyph atlas full (%dx%d)", AtlasSize, AtlasSize)
	}
	for row := 0; row < h; row++ {
		start := r.Frame.Atlas.PixOffset(a.x, a.y+row)
		copy(r.Frame.Atlas.Pix[start:start+w*4], pixels[row*w*4:])
	}
	uv := Rect{float32(a.x) / AtlasSize, float32(a.y) / AtlasSize, float32(w) / AtlasSize, float32(h) / AtlasSize}
	slot := image.Rect(a.x, a.y, a.x+w, a.y+h)
	if r.glyphSlots == nil {
		r.glyphSlots = make(map[uint64]image.Rectangle)
	}
	r.glyphSlots[key] = slot
	r.changedAtlas(slot)
	a.bottom = max(a.bottom, a.y+h+1)
	a.x += w + 1
	return uv, nil
}

// Check the atlas itself so a hash collision cannot substitute another glyph.
func (r *Encoder) sameGlyph(slot image.Rectangle, pixels []byte) bool {
	n := slot.Dx() * 4
	for y := slot.Min.Y; y < slot.Max.Y; y++ {
		i := r.Frame.Atlas.PixOffset(slot.Min.X, y)
		if !bytes.Equal(r.Frame.Atlas.Pix[i:i+n], pixels[:n]) {
			return false
		}
		pixels = pixels[n:]
	}
	return true
}

func (r *Encoder) DrawGlyph(uv Rect, tint FloatColor, b Rect) error {
	dst := b
	dst.X = float32(math.Round(float64(b.X*r.Scale))) / r.Scale
	dst.Y = float32(math.Round(float64(b.Y*r.Scale))) / r.Scale
	return r.quad(dst, tint, uv)
}

func (r *Encoder) DrawImage(uv Rect, tint FloatColor, b Rect) error {
	return r.quad(b, tint, uv)
}

// DrawLinearImage keeps the clamp rectangle independent of cropped UVs.
func (r *Encoder) DrawLinearImage(bounds image.Rectangle, uv, dst Rect) error {
	r.linear = bounds
	err := r.quad(dst, FloatColor{1, 1, 1, 1}, uv)
	r.linear = image.Rectangle{}
	return err
}

func (a *glyphAtlas) nextImage(size image.Point, width int) image.Rectangle {
	if a.x+size.X > width {
		a.x, a.y = 0, a.bottom
	}
	b := image.Rectangle{Min: image.Pt(a.x, a.y), Max: image.Pt(a.x+size.X, a.y+size.Y)}
	a.x, a.bottom = b.Max.X+1, max(a.bottom, b.Max.Y+1)
	return b
}

const imageAtlasLimit = 8192

// When the first row scrolls away, leave its slots available for incoming
// images instead of shifting and uploading every remaining poster. Only
// skip whole slots that the normal packer would have allocated, and only
// when they lead to an exact hit in the existing texture.
func (r *Encoder) imageSlot(size image.Point, previous image.Rectangle) image.Rectangle {
	width := max(4096, r.Frame.Atlas.Rect.Dx())
	// A nearly full shelf can waste most of its last image's width.
	// Allow one extra storage tile on WebGL when that fits another
	// image, avoiding a much larger vertical resize on the next scroll.
	if width == 4096 && r.Frame.MaxTexture >= 4096+256 && r.images.x <= width &&
		r.images.x+size.X > width && r.images.x+size.X <= width+min(256, size.X/2) {
		width += 256
	}
	next := r.images
	b := next.nextImage(size, width)
	if r.Frame.AtlasRegions != nil && b != previous {
		for i, gap := range r.gaps {
			if gap.Size() == size && (gap == previous || previous.Empty()) {
				r.gaps = append(r.gaps[:i], r.gaps[i+1:]...)
				return gap
			}
		}
		if previous.Size() == size && previous.In(r.Frame.Atlas.Rect) {
			probe, slot := next, b
			n := len(r.gaps)
			for len(r.gaps) < 64 && (slot.Min.Y < previous.Min.Y || slot.Min.Y == previous.Min.Y && slot.Min.X < previous.Min.X) {
				r.gaps = append(r.gaps, slot)
				slot = probe.nextImage(size, width)
				if slot == previous {
					r.images = probe
					return slot
				}
			}
			r.gaps = r.gaps[:n]
		}
	}
	if b.Max.X <= imageAtlasLimit && b.Max.Y <= imageAtlasLimit {
		r.images = next
	}
	return b
}

// PlaceImage packs the current frame's images below the glyphs. Reusing the
// same rectangle on consecutive frames needs no upload: earlier placements
// in this frame cannot overlap it. UVs use the same units as cached glyphs.
func (r *Encoder) PlaceImage(src image.Image, previous, dirty image.Rectangle) (image.Rectangle, error) {
	const limit = imageAtlasLimit
	size := src.Bounds().Size()
	var b image.Rectangle
	if size.X > 0 && size.Y > 0 && size.X <= limit && size.Y <= limit {
		b = r.imageSlot(size, previous)
	}
	if b.Empty() || b.Max.X > limit || b.Max.Y > limit {
		return image.Rectangle{}, fmt.Errorf("goi: image atlas full: cannot fit %dx%d (maximum %dx%d)", size.X, size.Y, limit, limit)
	}
	if b == previous && dirty.Empty() {
		return b, nil
	}
	atlas := r.Frame.Atlas
	if !b.In(atlas.Rect) {
		// Round storage up in tiles, rather than allocating the maximum
		// texture for a window with a single thumbnail.
		w, h := max(atlas.Rect.Dx(), (b.Max.X+255)&^255), max(atlas.Rect.Dy(), (b.Max.Y+255)&^255)
		next := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(next, atlas.Rect, atlas, image.Point{}, draw.Src)
		r.Frame.Atlas, atlas = next, next
		r.Frame.AtlasDirty, r.Frame.AtlasUpdate = true, image.Rectangle{}
	}
	// The GPU consumes straight RGBA bytes, just like glyph masks.
	update := b
	if b == previous {
		update = dirty.Sub(src.Bounds().Min).Add(b.Min).Intersect(b)
	}
	start := src.Bounds().Min.Add(update.Min.Sub(b.Min))
	switch pixels := src.(type) {
	case *image.NRGBA:
		for row := 0; row < update.Dy(); row++ {
			to := atlas.PixOffset(update.Min.X, update.Min.Y+row)
			from := pixels.PixOffset(start.X, start.Y+row)
			copy(atlas.Pix[to:to+4*update.Dx()], pixels.Pix[from:])
		}
	case *image.YCbCr, *image.Gray:
		// Opaque pixels have identical straight and premultiplied bytes.
		// RGBA destinations enable image/draw's optimized JPEG conversion.
		draw.Draw(atlas, update, src, start, draw.Src)
	default:
		dst := &image.NRGBA{Pix: atlas.Pix, Stride: atlas.Stride, Rect: atlas.Rect}
		draw.Draw(dst, update, src, start, draw.Src)
	}
	r.Frame.ImageVersion++
	r.changedAtlas(update)
	return b, nil
}
