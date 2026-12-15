//go:build !sdl3

package goi

import (
	"fmt"
	"image"
	"math"

	"github.com/loissascha/goi/internal/render"
)

type Rect struct{ X, Y, W, H float32 }
type clipRect struct{ X, Y, W, H int32 }
type Point struct{ X, Y float32 }
type FloatColor struct{ R, G, B, A float32 }
type Vertex struct {
	Position Point
	Color    FloatColor
	TexCoord Point
}

// Renderer collects triangles for the current frame. The GPU and software
// paths consume the same clipped batches in declaration order.
type Renderer struct {
	renderBackend
	frame render.Frame
	clip  image.Rectangle
	scale float32
	color FloatColor
	atlas glyphAtlas
}

// A change in the rasterized font size invalidates all cached glyph UVs.
func (s *windowState) beginFrame(r *Renderer, w, h int, scale float32) {
	if r.frame.Atlas == nil || s.cache.size != max(1, int(math.Round(float64(s.theme.FontSize*scale)))) {
		r.resetAtlas()
	}
	r.begin(w, h, scale)
}

func (r *Renderer) begin(w, h int, scale float32) {
	r.frame.Bounds = image.Rect(0, 0, w, h)
	r.clip = r.frame.Bounds
	r.scale = scale
	r.frame.Vertices = r.frame.Vertices[:0]
	r.frame.Batches = r.frame.Batches[:0]
}

func (r *Renderer) SetClipRect(b *clipRect) error {
	r.clip = r.frame.Bounds
	if b != nil {
		px := func(i int32) int { return int(math.Round(float64(float32(i) * r.scale))) }
		r.clip = r.frame.Bounds.Intersect(image.Rect(px(b.X), px(b.Y), px(b.X+b.W), px(b.Y+b.H)))
	}
	return nil
}

func (r *Renderer) SetDrawColor(red, green, blue, alpha uint8) error {
	r.color = FloatColor{float32(red) / 255, float32(green) / 255, float32(blue) / 255, float32(alpha) / 255}
	return nil
}
func (r *Renderer) Clear() error {
	r.frame.Vertices = r.frame.Vertices[:0]
	r.frame.Batches = r.frame.Batches[:0]
	r.frame.Background = render.FloatColor(r.color)
	return nil
}
func (r *Renderer) RenderFillRect(b *Rect) error {
	return r.quad(*b, r.color, Rect{})
}

func (r *Renderer) quad(b Rect, c FloatColor, uv Rect) error {
	v := [4]Vertex{
		{Point{b.X, b.Y}, c, Point{uv.X, uv.Y}},
		{Point{b.X + b.W, b.Y}, c, Point{uv.X + uv.W, uv.Y}},
		{Point{b.X + b.W, b.Y + b.H}, c, Point{uv.X + uv.W, uv.Y + uv.H}},
		{Point{b.X, b.Y + b.H}, c, Point{uv.X, uv.Y + uv.H}},
	}
	return r.appendGeometry(v[:], []int32{0, 1, 2, 0, 2, 3}, uv.W != 0)
}

// RenderGeometry draws colored triangles, optionally indexed. Pass nil for texture.
func (r *Renderer) RenderGeometry(texture *Texture, v []Vertex, indices []int32) error {
	if texture != nil {
		return fmt.Errorf("goi: native RenderGeometry expects untextured triangles")
	}
	return r.appendGeometry(v, indices, false)
}
func (r *Renderer) appendGeometry(v []Vertex, indices []int32, textured bool) error {
	n := len(v)
	if len(indices) > 0 {
		n = len(indices)
	}
	if n%3 != 0 {
		return fmt.Errorf("goi: incomplete triangle")
	}
	if n == 0 || r.clip.Empty() {
		return nil
	}
	first := len(r.frame.Vertices)
	for j := 0; j < n; j++ {
		i := j
		if len(indices) > 0 {
			i = int(indices[j])
		}
		if i < 0 || i >= len(v) {
			r.frame.Vertices = r.frame.Vertices[:first]
			return fmt.Errorf("goi: vertex index %d out of bounds", i)
		}
		vertex := v[i]
		vertex.Position.X *= r.scale
		vertex.Position.Y *= r.scale
		if !textured {
			vertex.TexCoord = Point{0.5 / atlasSize, 0.5 / atlasSize}
		}
		r.frame.Vertices = append(r.frame.Vertices, render.Vertex{
			Position: render.Point(vertex.Position),
			Color:    render.FloatColor(vertex.Color),
			TexCoord: render.Point(vertex.TexCoord),
		})
	}
	if l := len(r.frame.Batches); l > 0 && r.frame.Batches[l-1].Clip == r.clip {
		r.frame.Batches[l-1].Count += n
	} else {
		r.frame.Batches = append(r.frame.Batches, render.Batch{Clip: r.clip, First: first, Count: n})
	}
	return nil
}

// Glyphs share a texture. The top-left pixel is opaque white for solid fills.
const atlasSize = render.AtlasSize

type glyphAtlas struct{ x, y, bottom int }

func (r *Renderer) resetAtlas() {
	a := &r.atlas
	r.frame.Atlas = image.NewRGBA(image.Rect(0, 0, atlasSize, atlasSize))
	copy(r.frame.Atlas.Pix, []byte{255, 255, 255, 255})
	a.x, a.y, a.bottom = 1, 2, 2
	r.frame.AtlasDirty = true
}

type Texture struct {
	uv   Rect
	tint FloatColor
}

func (t *Texture) Destroy() {}
func (t *Texture) SetColorMod(r, g, b uint8) error {
	t.tint.R, t.tint.G, t.tint.B = float32(r)/255, float32(g)/255, float32(b)/255
	return nil
}
func (t *Texture) SetAlphaMod(a uint8) error { t.tint.A = float32(a) / 255; return nil }
func newGlyphTexture(r *Renderer, w, h int, pixels []byte) (*Texture, error) {
	a := &r.atlas
	if a.x+w >= atlasSize {
		a.x = 1
		a.y = a.bottom
	}
	if a.y+h >= atlasSize || w >= atlasSize-1 {
		return nil, fmt.Errorf("goi: glyph atlas full (%dx%d)", atlasSize, atlasSize)
	}
	for row := 0; row < h; row++ {
		start := r.frame.Atlas.PixOffset(a.x, a.y+row)
		copy(r.frame.Atlas.Pix[start:start+w*4], pixels[row*w*4:])
	}
	uv := Rect{float32(a.x) / atlasSize, float32(a.y) / atlasSize, float32(w) / atlasSize, float32(h) / atlasSize}
	a.bottom = max(a.bottom, a.y+h+1)
	a.x += w + 1
	r.frame.AtlasDirty = true
	return &Texture{uv: uv}, nil
}
func (r *Renderer) RenderTexture(t *Texture, _ *Rect, b *Rect) error {
	dst := *b
	dst.X = float32(math.Round(float64(b.X*r.scale))) / r.scale
	dst.Y = float32(math.Round(float64(b.Y*r.scale))) / r.scale
	return r.quad(dst, t.tint, t.uv)
}
