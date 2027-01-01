// Package plot provides interactive charts and offline export. Coordinates
// use float64; time axes take Unix seconds, including fractional seconds.
package plot

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/loissascha/goi"
)

type Point struct{ X, Y float64 }
type Interval struct{ Min, Max float64 }

func (r Interval) valid() bool {
	return finite(r.Min) && finite(r.Max) && r.Min < r.Max && finite(r.Max-r.Min)
}
func finite(x float64) bool           { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func clamp(v, lo, hi float64) float64 { return min(hi, max(lo, v)) }

type Scale uint8

const (
	Linear Scale = iota
	Time
	Log
)

type Axis struct {
	Label  string
	Scale  Scale
	Range  Interval // zero or invalid means autoscale
	Format func(float64) string
}

func (a Axis) mapValue(x float64) float64 {
	if a.Scale == Log {
		return math.Log10(x)
	}
	return x
}
func (a Axis) inverse(x float64) float64 {
	if a.Scale == Log {
		return math.Pow(10, x)
	}
	return x
}
func (a Axis) fraction(x float64) float64 {
	lo, hi := a.mapValue(a.Range.Min), a.mapValue(a.Range.Max)
	return (a.mapValue(x) - lo) / (hi - lo)
}
func (a Axis) at(t float64) float64 {
	lo, hi := a.mapValue(a.Range.Min), a.mapValue(a.Range.Max)
	return a.inverse(lo + (hi-lo)*t)
}
func (a Axis) label(x float64) string {
	if a.Format != nil {
		return a.Format(x)
	}
	if a.Scale == Time {
		format := "15:04:05"
		if a.Range.Max-a.Range.Min >= 86400 {
			format = "Jan 02 15:04"
		}
		return time.Unix(int64(x), 0).UTC().Format(format)
	}
	return fmt.Sprintf("%.4g", x)
}
func (a Axis) Ticks(n int) []float64 {
	if !a.Range.valid() || n < 1 {
		return nil
	}
	n = min(100, n)
	lo, hi := a.mapValue(a.Range.Min), a.mapValue(a.Range.Max)
	raw := (hi - lo) / float64(n)
	step := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, s := range []float64{1, 2, 5, 10} {
		if step*s >= raw {
			step *= s
			break
		}
	}
	if a.Scale == Log && hi-lo >= 1 {
		step = max(1, step)
	}
	if !finite(step) || step <= 0 {
		return nil
	}
	var ticks []float64
	start := math.Ceil(lo/step) * step
	for i := 0; i <= n+1; i++ {
		v := start + float64(i)*step
		if v > hi {
			break
		}
		ticks = append(ticks, a.inverse(v))
	}
	return ticks
}

type Kind uint8

const (
	Line Kind = iota
	Area
	Bar
	Scatter
	Histogram
	Pie
	Donut
	Heatmap
	Candlestick
	Spectrogram
)

type Candle struct{ X, Open, High, Low, Close float64 }
type Series struct {
	Name    string
	Kind    Kind
	Points  []Point
	Candles []Candle
	Grid    [][]float64 // rows from bottom to top; NaN means missing
	Color   goi.Color
	Right   bool
	Sorted  bool // ascending finite X; enables binary search and reduction
}
type Annotation struct {
	Point
	Text string
}
type Chart struct {
	Title       string
	X, Y, Right Axis
	Series      []Series
	Notes       []Annotation
}

func Values(name string, values []float64) Series {
	p := make([]Point, len(values))
	for i, y := range values {
		p[i] = Point{float64(i), y}
	}
	return Series{Name: name, Points: p, Sorted: true}
}
func Bins(values []float64, count int) Series {
	count = min(65536, max(1, count))
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, x := range values {
		if finite(x) {
			lo = min(lo, x)
			hi = max(hi, x)
		}
	}
	if !finite(lo) {
		return Series{Kind: Histogram}
	}
	if lo == hi {
		lo -= .5
		hi += .5
	}
	step := (hi - lo) / float64(count)
	p := make([]Point, count)
	for i := range p {
		p[i].X = lo + (float64(i)+.5)*step
	}
	for _, x := range values {
		if finite(x) {
			p[max(0, min(count-1, int((x-lo)/step)))].Y++
		}
	}
	return Series{Kind: Histogram, Points: p, Sorted: true}
}

// Ring is a single-owner fixed-capacity stream. AppendTo returns chronological
// samples and can reuse a previous destination slice.
type Ring struct {
	data       []Point
	next, size int
}

func NewRing(capacity int) *Ring { return &Ring{data: make([]Point, max(1, capacity))} }
func (r *Ring) Push(p Point) {
	r.data[r.next] = p
	r.next = (r.next + 1) % len(r.data)
	r.size = min(len(r.data), r.size+1)
}
func (r *Ring) AppendTo(dst []Point) []Point {
	if r.size < len(r.data) {
		return append(dst, r.data[:r.size]...)
	}
	return append(append(dst, r.data[r.next:]...), r.data[:r.next]...)
}

func visible(data []Point, domain Interval) []Point {
	a := sort.Search(len(data), func(i int) bool { return data[i].X >= domain.Min })
	b := sort.Search(len(data), func(i int) bool { return data[i].X > domain.Max })
	return data[max(0, a-1):min(len(data), b+1)]
}

// Reduce keeps first, last and both extrema in original order per pixel,
// plus one sample beyond each edge for clipping. X must be sorted and
// finite. Each run of non-finite Y values starts a new path.
func Reduce(dst, data []Point, x Axis, pixels int) []Point {
	if !x.Range.valid() || pixels <= 0 {
		return dst
	}
	data = visible(data, x.Range)
	if len(data) <= pixels*4 {
		return append(dst, data...)
	}
	// Hoist the scale out of the hot loop for linear/time data.
	scale := float64(pixels) / (x.Range.Max - x.Range.Min)
	column := func(p Point) int {
		if x.Scale != Log {
			return int(math.Floor((p.X - x.Range.Min) * scale))
		}
		return int(math.Floor(x.fraction(p.X) * float64(pixels)))
	}
	for i := 0; i < len(data); {
		if !finite(data[i].Y) || !finite(x.mapValue(data[i].X)) {
			dst = append(dst, Point{data[i].X, math.NaN()})
			for i < len(data) && (!finite(data[i].Y) || !finite(x.mapValue(data[i].X))) {
				i++
			}
			continue
		}
		first, low, high, col := i, i, i, column(data[i])
		i++
		for i < len(data) && finite(data[i].Y) && column(data[i]) == col {
			if data[i].Y < data[low].Y {
				low = i
			}
			if data[i].Y > data[high].Y {
				high = i
			}
			i++
		}
		prev := -1
		for _, j := range [...]int{first, min(low, high), max(low, high), i - 1} {
			if j != prev {
				dst = append(dst, data[j])
				prev = j
			}
		}
	}
	return dst
}

func (c Chart) axes() (Axis, Axis, Axis) {
	x, y, right := c.X, c.Y, c.Right
	type extent struct {
		lo, hi float64
		have   bool
	}
	var ex, ey, er extent
	add := func(e *extent, a Axis, v float64) {
		if !finite(v) || a.Scale == Log && v <= 0 {
			return
		}
		if !e.have {
			*e = extent{v, v, true}
		} else {
			e.lo = min(e.lo, v)
			e.hi = max(e.hi, v)
		}
	}
	for _, s := range c.Series {
		e, a := &ey, y
		if s.Right {
			e, a = &er, right
		}
		if s.Kind == Pie || s.Kind == Donut {
			continue
		}
		if s.Kind == Bar || s.Kind == Area || s.Kind == Histogram {
			add(e, a, 0)
		}
		if x.Range.valid() && a.Range.valid() && (x.Scale != Log || x.Range.Min > 0) && (a.Scale != Log || a.Range.Min > 0) {
			continue
		}
		points := s.Points
		if s.Sorted && len(points) > 0 {
			if x.Scale != Log {
				add(&ex, x, points[0].X)
				add(&ex, x, points[len(points)-1].X)
				if s.Kind == Bar || s.Kind == Histogram {
					pad := (points[len(points)-1].X - points[0].X) / float64(max(1, len(points)-1)) / 2
					add(&ex, x, points[0].X-pad)
					add(&ex, x, points[len(points)-1].X+pad)
				}
			}
			if x.Range.valid() {
				points = visible(points, x.Range)
			}
		}
		for _, p := range points {
			if !s.Sorted || x.Scale == Log {
				add(&ex, x, p.X)
			}
			if !x.Range.valid() || p.X >= x.Range.Min && p.X <= x.Range.Max {
				add(e, a, p.Y)
			}
		}
		for _, p := range s.Candles {
			add(&ex, x, p.X)
			add(e, a, p.Low)
			add(e, a, p.High)
		}
		for j, row := range s.Grid {
			add(&ex, x, 0)
			add(&ex, x, float64(len(row)))
			add(e, a, 0)
			add(e, a, float64(j+1))
		}
	}
	finish := func(a Axis, e extent, pad float64) Axis {
		if a.Range.valid() && (a.Scale != Log || a.Range.Min > 0) {
			return a
		}
		if !e.have {
			e.lo, e.hi = 1, 10
		}
		l, h := a.mapValue(e.lo), a.mapValue(e.hi)
		if h == l {
			l -= .5
			h += .5
		}
		d := (h - l) * pad
		a.Range = Interval{a.inverse(l - d), a.inverse(h + d)}
		return a
	}
	return finish(x, ex, 0), finish(y, ey, .05), finish(right, er, .05)
}
