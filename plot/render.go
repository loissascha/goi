package plot

import (
	"fmt"
	"html"
	"image"
	"image/draw"
	"image/png"
	"io"
	"math"
	"strings"

	"github.com/loissascha/goi"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

type color = goi.Color

var palette = []color{{R: 80, G: 177, B: 255, A: 255}, {R: 255, G: 161, B: 78, A: 255}, {R: 77, G: 211, B: 154, A: 255}, {R: 219, G: 123, B: 246, A: 255}, {R: 236, G: 93, B: 110, A: 255}}

func (s Series) ink(i int) color {
	if s.Color.A != 0 {
		return s.Color
	}
	return palette[i%len(palette)]
}

type surface struct {
	img    *image.NRGBA
	svg    *strings.Builder
	raster vector.Rasterizer
}

func (c *surface) rect(x, y, w, h int, k color) {
	if w <= 0 || h <= 0 {
		return
	}
	if c.svg != nil {
		fmt.Fprintf(c.svg, `<rect x="%d" y="%d" width="%d" height="%d" fill="#%02x%02x%02x" opacity="%.3f"/>`, x, y, w, h, k.R, k.G, k.B, float64(k.A)/255)
		return
	}
	draw.Draw(c.img, image.Rect(x, y, x+w, y+h), image.NewUniform(k), image.Point{}, draw.Over)
}
func (c *surface) line(x, y, a, b int, k color) {
	if c.svg != nil {
		fmt.Fprintf(c.svg, `<path d="M%d %dL%d %d" stroke="#%02x%02x%02x" opacity="%.3f"/>`, x, y, a, b, k.R, k.G, k.B, float64(k.A)/255)
		return
	}
	steps := max(1, int(max(math.Abs(float64(a-x)), math.Abs(float64(b-y)))))
	for j := 0; j <= steps; j++ {
		c.img.SetNRGBA(x+(a-x)*j/steps, y+(b-y)*j/steps, k)
	}
}
func (c *surface) text(x, y int, label string, k color) {
	if c.svg != nil {
		fmt.Fprintf(c.svg, `<text x="%d" y="%d" font-size="12" font-family="monospace" fill="#%02x%02x%02x">%s</text>`, x, y, k.R, k.G, k.B, html.EscapeString(label))
		return
	}
	d := font.Drawer{Dst: c.img, Src: image.NewUniform(k), Face: basicfont.Face7x13, Dot: fixed.P(x, y)}
	d.DrawString(label)
}
func (c *surface) polygon(points []image.Point, k color) {
	if len(points) < 3 {
		return
	}
	if c.svg != nil {
		fmt.Fprintf(c.svg, `<polygon fill="#%02x%02x%02x" opacity="%.3f" points="`, k.R, k.G, k.B, float64(k.A)/255)
		for _, p := range points {
			fmt.Fprintf(c.svg, "%d,%d ", p.X, p.Y)
		}
		c.svg.WriteString(`"/>`)
		return
	}
	r := image.Rectangle{Min: points[0], Max: points[0]}
	for _, p := range points {
		r.Min.X = min(r.Min.X, p.X)
		r.Max.X = max(r.Max.X, p.X)
		r.Min.Y = min(r.Min.Y, p.Y)
		r.Max.Y = max(r.Max.Y, p.Y)
	}
	r = r.Intersect(c.img.Bounds())
	if r.Empty() {
		return
	}
	z := &c.raster
	z.Reset(r.Dx(), r.Dy())
	for i, p := range points {
		x, y := float32(p.X-r.Min.X), float32(p.Y-r.Min.Y)
		if i == 0 {
			z.MoveTo(x, y)
		} else {
			z.LineTo(x, y)
		}
	}
	z.ClosePath()
	z.Draw(c.img, r, image.NewUniform(k), image.Point{})
}

type frame struct {
	plot           image.Rectangle
	width, height  int
	x, y, right    Axis
	second, radial bool
}

func (c Chart) frame(w, h int) frame {
	x, y, r := c.axes()
	f := frame{width: w, height: h, x: x, y: y, right: r}
	for _, s := range c.Series {
		f.second = f.second || s.Right
		f.radial = f.radial || s.Kind == Pie || s.Kind == Donut
	}
	padding := 22
	if f.second {
		padding = 78
	}
	f.plot = image.Rect(64, 43, w-padding, h-40)
	return f
}

func (f frame) background(dst *surface, c Chart, t goi.Theme) {
	dst.rect(0, 0, f.width, f.height, t.Background)
	dst.text(8, 15, c.Title, t.Text)
	offset := 8
	for i, s := range c.Series {
		dst.text(offset, 31, s.Name, s.ink(i))
		offset += len(s.Name)*7 + 15
	}
	if f.radial {
		return
	}
	b := f.plot
	dst.rect(b.Min.X, b.Min.Y, b.Dx(), b.Dy(), t.Surface)
	for _, v := range f.x.Ticks(max(1, b.Dx()/105)) {
		x := b.Min.X + int(f.x.fraction(v)*float64(b.Dx()))
		dst.line(x, b.Min.Y, x, b.Max.Y, t.Divider)
		label := f.x.label(v)
		dst.text(max(0, min(f.width-7*len(label), x-len(label)*3)), b.Max.Y+16, label, t.Muted)
	}
	for _, v := range f.y.Ticks(max(1, b.Dy()/38)) {
		y := b.Max.Y - int(f.y.fraction(v)*float64(b.Dy()))
		dst.line(b.Min.X, y, b.Max.X, y, t.Divider)
		dst.text(3, y+4, f.y.label(v), t.Muted)
	}
	if f.second {
		for _, v := range f.right.Ticks(max(1, b.Dy()/38)) {
			y := b.Max.Y - int(f.right.fraction(v)*float64(b.Dy()))
			dst.text(b.Max.X+4, y+4, f.right.label(v), t.Muted)
		}
		dst.text(b.Max.X+3, 36, f.right.Label, t.Text)
	}
	dst.text(3, 43, f.y.Label, t.Text)
	dst.text(f.width/2-3*len(f.x.Label), f.height-5, f.x.Label, t.Text)
}

// Liang-Barsky clipping, before conversion to bounded pixel coordinates.
func clip(a, b Point) (Point, Point, bool) {
	dx, dy := b.X-a.X, b.Y-a.Y
	if !finite(dx) || !finite(dy) {
		return a, b, false
	}
	l, r := 0., 1.
	for _, pair := range [4]Point{{-dx, a.X}, {dx, 1 - a.X}, {-dy, a.Y}, {dy, 1 - a.Y}} {
		if pair.X == 0 {
			if pair.Y < 0 {
				return a, b, false
			}
			continue
		}
		v := pair.Y / pair.X
		if pair.X < 0 {
			l = max(l, v)
		} else {
			r = min(r, v)
		}
		if l > r {
			return a, b, false
		}
	}
	return Point{a.X + dx*l, a.Y + dy*l}, Point{a.X + dx*r, a.Y + dy*r}, true
}
func (f frame) pixel(p Point) image.Point {
	return image.Pt(f.plot.Min.X+int(clamp(p.X, 0, 1)*float64(f.plot.Dx())), f.plot.Max.Y-int(clamp(p.Y, 0, 1)*float64(f.plot.Dy())))
}
func (f frame) draw(dst *surface, c Chart, t goi.Theme, scratch []Point) []Point {
	for i, s := range c.Series {
		k := s.ink(i)
		y := f.y
		if s.Right {
			y = f.right
		}
		if s.Kind == Pie || s.Kind == Donut {
			f.pie(dst, s)
			continue
		}
		if s.Kind == Heatmap || s.Kind == Spectrogram {
			f.grid(dst, s, y)
			continue
		}
		if s.Kind == Candlestick {
			w := max(1, f.plot.Dx()/max(1, len(s.Candles)*3))
			for _, v := range s.Candles {
				x := f.x.fraction(v.X)
				if !(x >= 0 && x <= 1) || !finite(y.fraction(v.Open)) || !finite(y.fraction(v.Close)) || !finite(y.fraction(v.High)) || !finite(y.fraction(v.Low)) {
					continue
				}
				p := f.pixel(Point{x, y.fraction(v.Open)})
				q := f.pixel(Point{x, y.fraction(v.Close)})
				ink := t.Success
				if v.Open > v.Close {
					ink = t.Danger
				}
				dst.line(p.X, f.pixel(Point{x, y.fraction(v.High)}).Y, p.X, f.pixel(Point{x, y.fraction(v.Low)}).Y, ink)
				left := max(f.plot.Min.X, p.X-w)
				dst.rect(left, min(p.Y, q.Y), min(f.plot.Max.X, p.X+w)-left, max(1, max(p.Y, q.Y)-min(p.Y, q.Y)), ink)
			}
			continue
		}
		data := s.Points
		if s.Sorted {
			if (s.Kind == Line || s.Kind == Area) && y.Scale != Log {
				scratch = Reduce(scratch[:0], data, f.x, f.plot.Dx())
				data = scratch
			} else {
				data = visible(data, f.x.Range)
			}
		}
		base := 0.
		if y.Scale != Log {
			base = clamp(y.fraction(0), 0, 1)
		}
		bottom := f.pixel(Point{0, base}).Y
		var prev Point
		have := false
		for _, v := range data {
			p := Point{f.x.fraction(v.X), y.fraction(v.Y)}
			if !finite(p.X) || !finite(p.Y) {
				have = false
				continue
			}
			switch s.Kind {
			case Bar, Histogram:
				if p.X < 0 || p.X > 1 {
					continue
				}
				q := f.pixel(p)
				w := max(1, f.plot.Dx()/max(1, len(data)))
				if s.Kind == Bar {
					w = max(1, w*4/5)
				}
				left := max(f.plot.Min.X, q.X-w/2)
				dst.rect(left, min(bottom, q.Y), min(f.plot.Max.X, q.X+(w+1)/2)-left, max(1, max(bottom, q.Y)-min(bottom, q.Y)), k)
			case Scatter:
				if p.X >= 0 && p.X <= 1 && p.Y >= 0 && p.Y <= 1 {
					q := f.pixel(p)
					dst.rect(q.X-1, q.Y-1, 3, 3, k)
				}
			default:
				if have {
					a, b, ok := clip(prev, p)
					if ok {
						l, r := f.pixel(a), f.pixel(b)
						if s.Kind == Area {
							fill := k
							fill.A = 80
							dst.polygon([]image.Point{l, r, {X: r.X, Y: bottom}, {X: l.X, Y: bottom}}, fill)
						}
						dst.line(l.X, l.Y, r.X, r.Y, k)
					}
				}
			}
			prev, have = p, true
		}
	}
	for _, note := range c.Notes {
		p := Point{f.x.fraction(note.X), f.y.fraction(note.Y)}
		if p.X >= 0 && p.X <= 1 && p.Y >= 0 && p.Y <= 1 {
			at := f.pixel(p)
			dst.text(at.X, at.Y, note.Text, t.Text)
		}
	}
	return scratch
}

func (f frame) pie(dst *surface, s Series) {
	total := 0.
	for _, v := range s.Points {
		if finite(v.Y) && v.Y > 0 {
			total += v.Y
		}
	}
	if total <= 0 || !finite(total) {
		return
	}
	center := image.Pt(f.width/2, f.height/2+12)
	r := float64(min(f.width, f.height-48)) / 2
	pos := func(a, r float64) image.Point { return center.Add(image.Pt(int(r*math.Cos(a)), int(r*math.Sin(a)))) }
	start := -math.Pi / 2
	for i, v := range s.Points {
		if !finite(v.Y) || v.Y <= 0 {
			continue
		}
		angle := v.Y / total * 2 * math.Pi
		n := max(2, int(angle*40))
		var pts []image.Point
		for j := 0; j <= n; j++ {
			pts = append(pts, pos(start+angle*float64(j)/float64(n), r))
		}
		if s.Kind == Donut {
			for j := n; j >= 0; j-- {
				pts = append(pts, pos(start+angle*float64(j)/float64(n), .55*r))
			}
		} else {
			pts = append(pts, center)
		}
		dst.polygon(pts, palette[i%len(palette)])
		start += angle
	}
}
func (f frame) grid(dst *surface, s Series, y Axis) {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, row := range s.Grid {
		for _, z := range row {
			if finite(z) {
				lo = min(lo, z)
				hi = max(hi, z)
			}
		}
	}
	for j, row := range s.Grid {
		for i, z := range row {
			if !finite(z) {
				continue
			}
			a := f.pixel(Point{f.x.fraction(float64(i)), y.fraction(float64(j))})
			b := f.pixel(Point{f.x.fraction(float64(i + 1)), y.fraction(float64(j + 1))})
			v := (z - lo) / max(1e-12, hi-lo)
			dst.rect(a.X, b.Y, b.X-a.X, a.Y-b.Y, color{R: uint8(v * 255), G: uint8(190 * math.Sqrt(v)), B: uint8(230 * (1 - v)), A: 255})
		}
	}
}

func validSize(w, h int) bool { return w >= 160 && h >= 110 && w <= 8192 && h <= 8192 && w*h <= 16<<20 }
func (c Chart) PNG(out io.Writer, w, h int, t goi.Theme) error {
	if !validSize(w, h) {
		return fmt.Errorf("plot: invalid size %dx%d", w, h)
	}
	dst := &surface{img: image.NewNRGBA(image.Rect(0, 0, w, h))}
	f := c.frame(w, h)
	f.background(dst, c, t)
	f.draw(dst, c, t, nil)
	return png.Encode(out, dst.img)
}
func (c Chart) SVG(out io.Writer, w, h int, t goi.Theme) error {
	if !validSize(w, h) {
		return fmt.Errorf("plot: invalid size %dx%d", w, h)
	}
	dst := &surface{svg: new(strings.Builder)}
	fmt.Fprintf(dst.svg, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d">`, w, h)
	f := c.frame(w, h)
	f.background(dst, c, t)
	f.draw(dst, c, t, nil)
	dst.svg.WriteString("</svg>")
	_, err := io.WriteString(out, dst.svg.String())
	return err
}
