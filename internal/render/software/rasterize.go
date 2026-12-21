//go:build !sdl3

package software

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/loissascha/goi/internal/render"
	xdraw "golang.org/x/image/draw"
)

func Rasterize(r *render.Frame) {
	rasterizeRegion(r, r.Bounds)
}

func rasterizeRegion(r *render.Frame, region image.Rectangle) {
	if r.ResizePixels() {
		region = r.Bounds
	}
	if region.Empty() {
		return
	}
	c := r.Background
	draw.Draw(r.Pixels, region, image.NewUniform(color.NRGBA{R: uint8(c.R * 255), G: uint8(c.G * 255), B: uint8(c.B * 255), A: 255}), image.Point{}, draw.Src)
	for _, b := range r.Batches {
		clip := region.Intersect(b.Clip)
		if clip.Empty() {
			continue
		}
		if b.Clear {
			if v := r.Video; v.Pixels != nil {
				draw.Draw(r.Pixels, clip, image.Black, image.Point{}, draw.Src)
				xdraw.ApproxBiLinear.Scale(r.Pixels.SubImage(clip).(*image.RGBA), v.Box, v.Pixels, v.Pixels.Rect, draw.Src, nil)
				continue
			}
			draw.Draw(r.Pixels, clip, image.Transparent, image.Point{}, draw.Src)
			continue
		}
		for i, end := b.First, b.First+b.Count; i < end; i += 3 {
			v := r.Vertices[i:end]
			if len(v) >= 6 && softwareQuad(r, clip, v[:6]) {
				i += 3
				continue
			}
			triangle(r, clip, v[0], v[1], v[2])
		}
	}
}

func edge(a, b, p render.Point) float32 { return (b.X-a.X)*(p.Y-a.Y) - (b.Y-a.Y)*(p.X-a.X) }
func inside(e float32, a, b render.Point) bool {
	return e > 0 || e == 0 && (b.Y < a.Y || b.Y == a.Y && b.X > a.X)
}

func triangle(r *render.Frame, clip image.Rectangle, a, b, c render.Vertex) {
	area := edge(a.Position, b.Position, c.Position)
	if area == 0 {
		return
	}
	if area < 0 {
		b, c = c, b
		area = -area
	}
	p, q, s := a.Position, b.Position, c.Position
	x0, y0 := max(clip.Min.X, int(min(p.X, q.X, s.X))), max(clip.Min.Y, int(min(p.Y, q.Y, s.Y)))
	x1 := min(clip.Max.X, int(math.Ceil(float64(max(p.X, q.X, s.X)))))
	y1 := min(clip.Max.Y, int(math.Ceil(float64(max(p.Y, q.Y, s.Y)))))
	if x1 <= x0 || y1 <= y0 {
		return
	}
	if a.Color == b.Color && a.Color == c.Color && a.TexCoord == b.TexCoord && a.TexCoord == c.TexCoord && solidUV(a.TexCoord) {
		solidTriangle(r, image.Rect(x0, y0, x1, y1), p, q, s, a.Color)
		return
	}
	// Thin wedges (e.g. color wheels) cover little of their bounding box.
	// Keep the edge tests at either end for the usual coverage convention.
	thin := x1-x0 > 16 && area < float32(x1-x0)*float32(y1-y0)*.5
	for y := y0; y < y1; y++ {
		left, right := x0, x1
		if thin {
			l, h := triangleSpan(x0, x1, float32(y)+.5, p, q, s)
			left, right = max(x0, l-1), min(x1, h+1)
		}
		for x := left; x < right; x++ {
			t := render.Point{X: float32(x) + 0.5, Y: float32(y) + 0.5}
			u, v, w := edge(q, s, t), edge(s, p, t), edge(p, q, t)
			if !inside(u, q, s) || !inside(v, s, p) || !inside(w, p, q) {
				continue
			}
			u /= area
			v /= area
			w /= area
			interp := func(i, j, k float32) float32 { return i*u + j*v + k*w }
			tx := int(render.AtlasSize * interp(a.TexCoord.X, b.TexCoord.X, c.TexCoord.X))
			ty := int(render.AtlasSize * interp(a.TexCoord.Y, b.TexCoord.Y, c.TexCoord.Y))
			sample := r.Atlas.RGBAAt(tx, ty)
			if ty < render.AtlasSize {
				sample.R, sample.G, sample.B = 255, 255, 255
			}
			alpha := float32(sample.A) / 255 * interp(a.Color.A, b.Color.A, c.Color.A)
			o := r.Pixels.PixOffset(x, y)
			pix := r.Pixels.Pix[o : o+4]
			mix := func(old, channel uint8, i, j, k float32) uint8 {
				return uint8(min(255, max(0, float32(old)*(1-alpha)+float32(channel)*alpha*interp(i, j, k)+0.5)))
			}
			pix[0] = mix(pix[0], sample.R, a.Color.R, b.Color.R, c.Color.R)
			pix[1] = mix(pix[1], sample.G, a.Color.G, b.Color.G, c.Color.G)
			pix[2] = mix(pix[2], sample.B, a.Color.B, b.Color.B, c.Color.B)
			pix[3] = overAlpha(pix[3], alpha)
		}
	}
}
