//go:build !sdl3

package goi

import (
	"fmt"
	"image"
	"math"

	"github.com/gogpu/gogpu"
	"github.com/gogpu/wgpu"
	"github.com/gogpu/wgpu/hal"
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

type batch struct {
	clip         image.Rectangle
	first, count int
}

// Renderer collects triangles for the current frame. The GPU and software
// paths consume the same clipped batches in declaration order.
type Renderer struct {
	ctx               *gogpu.Context
	device            *wgpu.Device
	bounds, clip      image.Rectangle
	scale             float32
	color, background FloatColor
	vertices          []Vertex
	batches           []batch
	atlas             glyphAtlas
	gpu               gpuPipeline
	pixels            *image.RGBA
	surface           *gogpu.Texture
}

// Device returns the borrowed wgpu device. Do not release it.
func (r *Renderer) Device() *wgpu.Device  { return r.device }
func (r *Renderer) Name() (string, error) { return r.ctx.Backend(), nil }

func (r *Renderer) begin(w, h int, scale float32) {
	r.bounds = image.Rect(0, 0, w, h)
	r.clip = r.bounds
	r.scale = scale
	r.vertices = r.vertices[:0]
	r.batches = r.batches[:0]
}
func (r *Renderer) close() {
	r.gpu.close()
	if r.surface != nil {
		r.surface.Destroy()
	}
}
func (r *Renderer) present() error {
	if r.device.HAL().Kind == hal.KindSoftware {
		return r.software()
	}
	return r.renderGPU()
}

func (r *Renderer) SetClipRect(b *clipRect) error {
	r.clip = r.bounds
	if b != nil {
		px := func(i int32) int { return int(math.Round(float64(float32(i) * r.scale))) }
		r.clip = r.bounds.Intersect(image.Rect(px(b.X), px(b.Y), px(b.X+b.W), px(b.Y+b.H)))
	}
	return nil
}

func (r *Renderer) SetDrawColor(red, green, blue, alpha uint8) error {
	r.color = FloatColor{float32(red) / 255, float32(green) / 255, float32(blue) / 255, float32(alpha) / 255}
	return nil
}
func (r *Renderer) Clear() error {
	r.vertices = r.vertices[:0]
	r.batches = r.batches[:0]
	r.background = r.color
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
	first := len(r.vertices)
	for j := 0; j < n; j++ {
		i := j
		if len(indices) > 0 {
			i = int(indices[j])
		}
		if i < 0 || i >= len(v) {
			r.vertices = r.vertices[:first]
			return fmt.Errorf("goi: vertex index %d out of bounds", i)
		}
		vertex := v[i]
		vertex.Position.X *= r.scale
		vertex.Position.Y *= r.scale
		if !textured {
			vertex.TexCoord = Point{0.5 / atlasSize, 0.5 / atlasSize}
		}
		r.vertices = append(r.vertices, vertex)
	}
	if l := len(r.batches); l > 0 && r.batches[l-1].clip == r.clip {
		r.batches[l-1].count += n
	} else {
		r.batches = append(r.batches, batch{r.clip, first, n})
	}
	return nil
}

// Glyphs share a texture. The top-left pixel is opaque white for solid fills.
const atlasSize = 1024

type glyphAtlas struct {
	img          *image.RGBA
	x, y, bottom int
	dirty        bool
}

func (a *glyphAtlas) reset() {
	a.img = image.NewRGBA(image.Rect(0, 0, atlasSize, atlasSize))
	copy(a.img.Pix, []byte{255, 255, 255, 255})
	a.x, a.y, a.bottom = 1, 2, 2
	a.dirty = true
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
		start := a.img.PixOffset(a.x, a.y+row)
		copy(a.img.Pix[start:start+w*4], pixels[row*w*4:])
	}
	uv := Rect{float32(a.x) / atlasSize, float32(a.y) / atlasSize, float32(w) / atlasSize, float32(h) / atlasSize}
	a.bottom = max(a.bottom, a.y+h+1)
	a.x += w + 1
	a.dirty = true
	return &Texture{uv: uv}, nil
}
func (r *Renderer) RenderTexture(t *Texture, _ *Rect, b *Rect) error {
	dst := *b
	dst.X = float32(math.Round(float64(b.X*r.scale))) / r.scale
	dst.Y = float32(math.Round(float64(b.Y*r.scale))) / r.scale
	return r.quad(dst, t.tint, t.uv)
}
