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

// softwareQuad recognizes pairs of axis-aligned triangles. Handle common
// full-window paints by rows instead of testing two triangles per pixel.
func softwareQuad(r *render.Frame, clip image.Rectangle, v []render.Vertex) bool {
	if v[0] != v[3] || v[2] != v[4] {
		return false
	}
	a, b, c, d := v[0], v[1], v[2], v[5]
	p, q := a.Position, c.Position
	if b.Position != (render.Point{X: q.X, Y: p.Y}) || d.Position != (render.Point{X: p.X, Y: q.Y}) ||
		p.X >= q.X || p.Y >= q.Y || a.Color != b.Color || c.Color != d.Color {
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
			if a.Color != c.Color {
				t := (float32(y) + .5 - p.Y) / (q.Y - p.Y)
				top, bottom := a.Color, c.Color
				color = spanColor{
					R: top.R + t*(bottom.R-top.R), G: top.G + t*(bottom.G-top.G),
					B: top.B + t*(bottom.B-top.B), A: top.A + t*(bottom.A-top.A),
				}
			}
			color.fill(r.Pixels, y, dst.Min.X, dst.Max.X)
		}
		return true
	}
	start, end := a.TexCoord, c.TexCoord
	if a.Color != c.Color || b.TexCoord != (render.Point{X: end.X, Y: start.Y}) || d.TexCoord != (render.Point{X: start.X, Y: end.Y}) {
		return false
	}
	if start.Y >= 1 {
		if color != (spanColor{R: 1, G: 1, B: 1, A: 1}) || start.X < 0 || start.X >= end.X || start.Y >= end.Y ||
			end.X*render.AtlasSize > float32(r.Atlas.Rect.Dx()) || end.Y*render.AtlasSize > float32(r.Atlas.Rect.Dy()) {
			return false
		}
		imageRows(r, dst, a, c)
		return true
	}
	// Glyph masks must map exactly one texel to each pixel.
	if float32(rect.Dx()) != (end.X-start.X)*render.AtlasSize || float32(rect.Dy()) != (end.Y-start.Y)*render.AtlasSize ||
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

func imageRows(r *render.Frame, dst image.Rectangle, a, c render.Vertex) {
	p, q := a.Position, c.Position
	start, end := a.TexCoord, c.TexCoord
	dx := (end.X - start.X) * render.AtlasSize / (q.X - p.X)
	dy := (end.Y - start.Y) * render.AtlasSize / (q.Y - p.Y)
	// Reuse the horizontal mapping across scanlines. Process wide images
	// in strips so scratch space stays bounded at high display scales.
	var offsets [1024]int
	for left := dst.Min.X; left < dst.Max.X; left += len(offsets) {
		n := min(dst.Max.X-left, len(offsets))
		for i := range n {
			offsets[i] = 4 * min(r.Atlas.Rect.Dx()-1, int(start.X*render.AtlasSize+(float32(left+i)+.5-p.X)*dx))
		}
		lastOpaque := -1
		for y := dst.Min.Y; y < dst.Max.Y; y++ {
			sy := min(r.Atlas.Rect.Dy()-1, int(start.Y*render.AtlasSize+(float32(y)+.5-p.Y)*dy))
			to := r.Pixels.PixOffset(left, y)
			row := r.Pixels.Pix[to : to+4*n]
			if sy == lastOpaque {
				copy(row, r.Pixels.Pix[to-r.Pixels.Stride:])
				continue
			}
			lastOpaque = sy
			src := r.Atlas.Pix[sy*r.Atlas.Stride : (sy+1)*r.Atlas.Stride]
			for _, offset := range offsets[:n] {
				pixel := src[offset : offset+4]
				if pixel[3] == 255 {
					binary.LittleEndian.PutUint32(row, binary.LittleEndian.Uint32(pixel))
				} else {
					// A repeated translucent row may have a different backdrop.
					lastOpaque = -1
					alpha := int(pixel[3])
					row[3] = uint8(alpha + (int(row[3])*(255-alpha)+127)/255)
					for i := range 3 {
						row[i] = uint8((int(pixel[i])*alpha + int(row[i])*(255-alpha) + 127) / 255)
					}
				}
				row = row[4:]
			}
		}
	}
}

type spanColor render.FloatColor

func overAlpha(dst uint8, alpha float32) uint8 {
	if dst == 255 {
		return 255
	}
	return uint8(min(255, float32(dst)+float32(255-dst)*alpha+.5))
}

func (c spanColor) blend(p []byte, alpha float32) {
	inv := 1 - alpha
	a := 255 * alpha
	p[0] = uint8(min(255, max(0, float32(p[0])*inv+a*c.R+.5)))
	p[1] = uint8(min(255, max(0, float32(p[1])*inv+a*c.G+.5)))
	p[2] = uint8(min(255, max(0, float32(p[2])*inv+a*c.B+.5)))
	p[3] = overAlpha(p[3], alpha)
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
	} else if c.A > 0 && c.A < 1 && c.R >= 0 && c.R <= 1 && c.G >= 0 && c.G <= 1 && c.B >= 0 && c.B <= 1 {
		// For normalized colors each output is already in [0,255].
		// Hoist the products and clamps out of the scanline loop; float
		// min/max per channel are particularly expensive on WASM.
		inv, a := 1-c.A, 255*c.A
		r, g, b := a*c.R, a*c.G, a*c.B
		for len(row) >= 4 {
			row[0] = uint8(float32(row[0])*inv + r + .5)
			row[1] = uint8(float32(row[1])*inv + g + .5)
			row[2] = uint8(float32(row[2])*inv + b + .5)
			row[3] = overAlpha(row[3], c.A)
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
		left, right := triangleSpan(clip.Min.X, clip.Max.X, float32(y)+.5, a, b, c)
		if left < right {
			spanColor(color).fill(r.Pixels, y, left, right)
		}
	}
}

func triangleSpan(left, right int, cy float32, a, b, c render.Point) (int, int) {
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
	return left, right
}
