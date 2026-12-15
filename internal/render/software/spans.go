//go:build !sdl3

package software

import (
	"encoding/binary"
	"image"
	"math"

	"github.com/loissascha/goi/internal/render"
)

func solidUV(p render.Point) bool {
	return p.X == 0.5/render.AtlasSize && p.Y == 0.5/render.AtlasSize
}

// Sample pixel centers with the same inclusive top/left and exclusive
// bottom/right convention as triangle. The result is a half-open interval.
func pixelEdge(v float32) int { return int(math.Ceil(float64(v) - 0.5)) }

// softwareQuad recognizes the two triangles emitted by quad. A glyph must
// map each destination pixel to exactly one atlas texel. Leave stretched,
// flipped, non-uniform or otherwise custom geometry to the triangle path.
func softwareQuad(r *render.Frame, clip image.Rectangle, v []render.Vertex) bool {
	if v[0] != v[3] || v[2] != v[4] {
		return false
	}
	a, b, c, d := v[0], v[1], v[2], v[5]
	p, q := a.Position, c.Position
	if b.Position != (render.Point{X: q.X, Y: p.Y}) || d.Position != (render.Point{X: p.X, Y: q.Y}) ||
		p.X >= q.X || p.Y >= q.Y || a.Color != b.Color || a.Color != c.Color || a.Color != d.Color {
		return false
	}
	rect := image.Rectangle{Min: image.Pt(pixelEdge(p.X), pixelEdge(p.Y)), Max: image.Pt(pixelEdge(q.X), pixelEdge(q.Y))}
	dst := rect.Intersect(clip)
	if dst.Empty() {
		return true
	}
	color := spanColor(a.Color)
	if solidUV(a.TexCoord) && a.TexCoord == b.TexCoord && a.TexCoord == c.TexCoord && a.TexCoord == d.TexCoord {
		for y := dst.Min.Y; y < dst.Max.Y; y++ {
			color.fill(r.Pixels, y, dst.Min.X, dst.Max.X)
		}
		return true
	}
	start, end := a.TexCoord, c.TexCoord
	if b.TexCoord != (render.Point{X: end.X, Y: start.Y}) || d.TexCoord != (render.Point{X: start.X, Y: end.Y}) ||
		float32(rect.Dx()) != (end.X-start.X)*render.AtlasSize || float32(rect.Dy()) != (end.Y-start.Y)*render.AtlasSize ||
		math.Abs(float64(p.X-float32(rect.Min.X))) > .001 || math.Abs(float64(p.Y-float32(rect.Min.Y))) > .001 ||
		math.Abs(float64(q.X-float32(rect.Max.X))) > .001 || math.Abs(float64(q.Y-float32(rect.Max.Y))) > .001 {
		return false
	}
	atlas := r.Atlas
	src := image.Pt(int(start.X*render.AtlasSize), int(start.Y*render.AtlasSize))
	if !rect.Sub(rect.Min).Add(src).In(atlas.Bounds()) {
		return false
	}
	src = src.Add(dst.Min.Sub(rect.Min))
	for y := dst.Min.Y; y < dst.Max.Y; y++ {
		from := atlas.PixOffset(src.X, src.Y+y-dst.Min.Y)
		to := r.Pixels.PixOffset(dst.Min.X, y)
		n := dst.Dx() * 4
		mask, row := atlas.Pix[from:from+n], r.Pixels.Pix[to:to+n]
		for i := 0; i < n; i += 4 {
			if alpha := mask[i+3]; alpha != 0 {
				color.blend(row[i:i+4], float32(alpha)/255*color.A)
			}
		}
	}
	return true
}

type spanColor render.FloatColor

func (c spanColor) blend(p []byte, alpha float32) {
	inv := 1 - alpha
	a := 255 * alpha
	p[0] = uint8(min(255, max(0, float32(p[0])*inv+a*c.R+.5)))
	p[1] = uint8(min(255, max(0, float32(p[1])*inv+a*c.G+.5)))
	p[2] = uint8(min(255, max(0, float32(p[2])*inv+a*c.B+.5)))
}

func (c spanColor) fill(dst *image.RGBA, y, x0, x1 int) {
	i := dst.PixOffset(x0, y)
	row := dst.Pix[i : i+(x1-x0)*4]
	if c.A == 1 {
		r := uint32(min(255, max(0, c.R*255+.5)))
		g := uint32(min(255, max(0, c.G*255+.5)))
		b := uint32(min(255, max(0, c.B*255+.5)))
		pixel := r | g<<8 | b<<16 | 0xff000000
		for len(row) >= 4 {
			binary.LittleEndian.PutUint32(row, pixel)
			row = row[4:]
		}
	} else if c.A != 0 {
		for len(row) >= 4 {
			c.blend(row[:4], c.A)
			row = row[4:]
		}
	}
}

// Rounded widgets use triangle fans. Intersect each edge with the scanline
// once instead of interpolating identical colors at every covered pixel.
func solidTriangle(r *render.Frame, clip image.Rectangle, a, b, c render.Point, color render.FloatColor) {
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		left, right := clip.Min.X, clip.Max.X
		cy := float32(y) + .5
		p := c
		for _, q := range [3]render.Point{a, b, c} {
			dy := q.Y - p.Y
			if dy == 0 {
				if !inside(edge(p, q, render.Point{X: 0, Y: cy}), p, q) {
					right = left
					break
				}
			} else {
				// Evaluate shared edges in the same direction in both
				// triangles to avoid rounding gaps or double blending.
				lo, hi := p, q
				if dy < 0 {
					lo, hi = hi, lo
				}
				x := pixelEdge(lo.X + (cy-lo.Y)*(hi.X-lo.X)/(hi.Y-lo.Y))
				if dy < 0 {
					left = max(left, x)
				} else {
					right = min(right, x)
				}
			}
			p = q
		}
		if left < right {
			spanColor(color).fill(r.Pixels, y, left, right)
		}
	}
}
