package goi

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/srwiley/rasterx"
	"golang.org/x/image/math/fixed"
)

// Path holds reusable contours in local coordinates. Start each contour with
// MoveTo. The zero value is ready to use. Do not copy a Path after first use.
type Path struct {
	ops  []pathOp
	open bool
}

type pathOp struct {
	kind   byte
	points [3]Point
}

// Reset removes all contours and retains storage.
func (p *Path) Reset() { p.ops = p.ops[:0]; p.open = false }

// MoveTo starts a contour at a.
func (p *Path) MoveTo(a Point) {
	p.ops = append(p.ops, pathOp{'M', [3]Point{a}})
	p.open = true
}

// LineTo draws a straight segment to b.
func (p *Path) LineTo(b Point) {
	if p.open {
		p.ops = append(p.ops, pathOp{'L', [3]Point{b}})
	}
}

// QuadTo draws a quadratic Bézier with control point c.
func (p *Path) QuadTo(c, end Point) {
	if p.open {
		p.ops = append(p.ops, pathOp{'Q', [3]Point{c, end}})
	}
}

// CubicTo draws a cubic Bézier with two control points.
func (p *Path) CubicTo(c1, c2, end Point) {
	if p.open {
		p.ops = append(p.ops, pathOp{'C', [3]Point{c1, c2, end}})
	}
}

// Close joins the current contour to its start.
func (p *Path) Close() {
	if p.open {
		p.ops = append(p.ops, pathOp{kind: 'Z'})
		p.open = false
	}
}

// FillPath fills all contours together using nonzero winding. Open contours
// are closed for the fill. The optional transform maps to window coordinates.
func (u *UI) FillPath(p *Path, c Color, t ...Transform) error {
	return u.drawPath(p, c, 0, option(t))
}

// StrokePath draws round joins and caps. Width is in logical units after
// applying the optional transform. Nonpositive widths draw nothing.
func (u *UI) StrokePath(p *Path, c Color, width float32, t ...Transform) error {
	if width <= 0 {
		return nil
	}
	return u.drawPath(p, c, width, option(t))
}

type pathStyle struct {
	transform    Transform
	scale, width float32
	color        Color
}

type pathRaster struct {
	style  pathStyle
	ops    []pathOp
	bounds image.Rectangle
	image  *DynamicImage
}

func (u *UI) drawPath(p *Path, c Color, width float32, t Transform) error {
	if !u.canDraw() {
		return fmt.Errorf("goi: expired UI")
	}
	if p == nil || len(p.ops) < 2 || c.A == 0 {
		return nil
	}
	s := u.Scale()
	style := pathStyle{t, s, width, c}
	clip := Rect{W: u.windowWidth, H: u.Height}
	if u.drawing != nil {
		clip = intersectRect(clip, u.canvasClip)
	}
	b, err := style.bounds(p, clip)
	if err != nil || b.Empty() {
		return err
	}
	if b.Dx() > 8192 || b.Dy() > 8192 || b.Dx()*b.Dy() > 16<<20 {
		return fmt.Errorf("goi: path raster too large: %v", b.Size())
	}
	// Snapshot commands by draw order: callers can reset and redraw the same
	// path several times before the renderer consumes the frame.
	cache := u.font
	if cache.pathCount == len(cache.paths) {
		cache.paths = append(cache.paths, pathRaster{})
	}
	r := &cache.paths[cache.pathCount]
	cache.pathCount++
	if r.style != style || r.bounds != b || !slices.Equal(r.ops, p.ops) {
		r.ops = append(r.ops[:0], p.ops...)
		r.style, r.bounds = style, b
		r.render()
	}
	return u.DrawImage(r.image, Rect{X: float32(b.Min.X) / s, Y: float32(b.Min.Y) / s, W: float32(b.Dx()) / s, H: float32(b.Dy()) / s}, ImageStretch)
}

// The control hull encloses every curve. Include the stroke and a fringe
// for antialiasing, then allocate only the visible physical pixels.
func (s pathStyle) bounds(p *Path, clip Rect) (image.Rectangle, error) {
	pad := s.width*s.scale/2 + 1
	if !(pad <= 32768) {
		return image.Rectangle{}, fmt.Errorf("goi: invalid path width")
	}
	left, top, right, bottom := float32(1e6), float32(1e6), float32(-1e6), float32(-1e6)
	for _, op := range p.ops {
		n := 1
		switch op.kind {
		case 'Z':
			continue
		case 'C':
			n = 3
		case 'Q':
			n = 2
		}
		for _, pt := range op.points[:n] {
			q := s.transform.Apply(pt)
			x, y := q.X*s.scale, q.Y*s.scale
			if !(x >= -1e6 && x <= 1e6 && y >= -1e6 && y <= 1e6) {
				return image.Rectangle{}, fmt.Errorf("goi: path coordinate out of range")
			}
			left, top, right, bottom = min(left, x), min(top, y), max(right, x), max(bottom, y)
		}
	}
	floor := func(x float32) int { return int(math.Floor(float64(x))) }
	ceil := func(x float32) int { return int(math.Ceil(float64(x))) }
	b := image.Rect(floor(left-pad), floor(top-pad), ceil(right+pad), ceil(bottom+pad))
	return b.Intersect(image.Rect(floor(clip.X*s.scale), floor(clip.Y*s.scale), ceil((clip.X+clip.W)*s.scale), ceil((clip.Y+clip.H)*s.scale))), nil
}

func (r *pathRaster) coverage() *image.Alpha {
	b, s := r.bounds, r.style
	mask := image.NewAlpha(image.Rectangle{Max: b.Size()})
	scan := rasterx.NewScannerGV(b.Dx(), b.Dy(), mask, mask.Rect)
	scan.SetColor(color.Opaque)
	var pen rasterx.Adder
	if s.width == 0 {
		pen = rasterx.NewFiller(b.Dx(), b.Dy(), scan)
	} else {
		stroke := rasterx.NewStroker(b.Dx(), b.Dy(), scan)
		stroke.SetStroke(max(2, fixed.Int26_6(math.Round(float64(s.width*s.scale)*64))), 4*64, rasterx.RoundCap, rasterx.RoundCap, rasterx.RoundGap, rasterx.Round)
		pen = stroke
	}
	point := func(pt Point) fixed.Point26_6 {
		q := s.transform.Apply(pt)
		return fixed.Point26_6{X: fixed.Int26_6(math.Round(float64(q.X*s.scale)*64)) - fixed.Int26_6(b.Min.X*64), Y: fixed.Int26_6(math.Round(float64(q.Y*s.scale)*64)) - fixed.Int26_6(b.Min.Y*64)}
	}
	open := false
	for _, op := range r.ops {
		p := op.points
		switch op.kind {
		case 'M':
			if open {
				pen.Stop(s.width == 0)
			}
			pen.Start(point(p[0]))
			open = true
		case 'L':
			pen.Line(point(p[0]))
		case 'Q':
			pen.QuadBezier(point(p[0]), point(p[1]))
		case 'C':
			pen.CubeBezier(point(p[0]), point(p[1]), point(p[2]))
		case 'Z':
			pen.Stop(true)
			open = false
		}
	}
	if open {
		pen.Stop(s.width == 0)
	}
	scan.Draw()
	return mask
}

func (r *pathRaster) render() {
	mask := r.coverage()
	if r.image == nil || r.image.Bounds() != mask.Rect {
		r.image = NewDynamicImage(image.NewNRGBA(mask.Rect))
	}
	pixels := r.image.src.(*image.NRGBA).Pix
	c := r.style.color
	for i, a := range mask.Pix {
		p := pixels[4*i : 4*i+4]
		p[0], p[1], p[2], p[3] = c.R, c.G, c.B, uint8((int(a)*int(c.A)+127)/255)
	}
	r.image.MarkDirty()
}
