//go:build !sdl3

package plot

import (
	"bytes"
	"encoding/xml"
	"github.com/loissascha/goi"
	"image/png"
	"math"
	"strings"
	"testing"
)

func million() []Point {
	p := make([]Point, 1000000)
	for i := range p {
		p[i] = Point{float64(i), math.Sin(float64(i) / 10)}
	}
	p[12345].Y = 9
	p[12346].Y = -7
	p[789000].Y = math.NaN()
	return p
}
func TestReduce(t *testing.T) {
	p := million()
	x := Axis{Range: Interval{0, 1000000}}
	got := Reduce(nil, p, x, 1000)
	if len(got) > 4010 {
		t.Fatal(len(got))
	}
	extrema := func(p []Point) [1000]Interval {
		var a [1000]Interval
		for i := range a {
			a[i] = Interval{math.Inf(1), math.Inf(-1)}
		}
		for _, v := range p {
			if finite(v.Y) {
				r := &a[int(v.X)/1000]
				r.Min = min(r.Min, v.Y)
				r.Max = max(r.Max, v.Y)
			}
		}
		return a
	}
	if extrema(got) != extrema(p) {
		t.Fatal("lost extrema")
	}
	gap := false
	for i, v := range got {
		if i > 0 && v.X <= got[i-1].X {
			t.Fatal(i)
		}
		if math.IsNaN(v.Y) {
			gap = true
		}
	}
	if !gap {
		t.Fatal("gap")
	}
	x.Range = Interval{100, 110}
	if len(Reduce(nil, p, x, 1000)) != 13 {
		t.Fatal("clip")
	}
}
func TestAxesExport(t *testing.T) {
	c := Chart{Title: "<a & b>", X: Axis{Scale: Log}, Series: []Series{{Name: "line", Points: []Point{{1, 2}, {10, 3}, {100, 4}}, Sorted: true}}}
	x, _, _ := c.axes()
	if x.fraction(10) != .5 || x.at(.5) != 10 || len(x.Ticks(4)) != 3 {
		t.Fatal(x)
	}
	if c.Nearest(9).Index != 1 || len(c.Table(1, 2)) != 2 {
		t.Fatal("data")
	}
	var b bytes.Buffer
	if err := c.SVG(&b, 600, 300, goi.Dark()); err != nil || !strings.Contains(b.String(), "&amp;") {
		t.Fatal(err)
	}
	if err := xml.Unmarshal(b.Bytes(), new(any)); err != nil {
		t.Fatal(err)
	}
	b.Reset()
	if err := c.PNG(&b, 600, 300, goi.Light()); err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(&b); err != nil {
		t.Fatal(err)
	}
	r := NewRing(3)
	for i := range 5 {
		r.Push(Point{X: float64(i)})
	}
	if r.AppendTo(nil)[0].X != 2 {
		t.Fatal("ring")
	}
}
func TestInteract(t *testing.T) {
	var v View
	c := Chart{Series: []Series{Values("y", []float64{1, 2, 3, 4, 5})}}
	h, err := goi.NewHeadless(goi.HeadlessOptions{}, func(u *goi.UI) { c.Draw(u, "plot", &v, 300) })
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	draw := func() {
		if _, err := h.Draw(); err != nil {
			t.Fatal(err)
		}
	}
	draw()
	if err = h.Click("plot"); err != nil {
		t.Fatal(err)
	}
	draw()
	if !v.Selected.Valid {
		t.Fatal("click")
	}
	h.Press(goi.KeyRight, goi.ModShift)
	draw()
	if !v.Range.valid() {
		t.Fatal("keyboard range")
	}
	h.Press(goi.KeyUp, 0)
	draw()
	if !v.X.valid() {
		t.Fatal("zoom")
	}
	h.Press(goi.KeyHome, 0)
	draw()
	if v.X.valid() {
		t.Fatal("reset")
	}
	h.Scroll(0, -80)
	draw()
	if !v.X.valid() {
		t.Fatal("wheel")
	}
	x := v.X
	h.Button(true)
	draw()
	h.Move(410, 150)
	draw()
	h.Button(false)
	draw()
	if v.X == x {
		t.Fatal("pan")
	}
}

func TestGallery(t *testing.T) {
	for _, kind := range []Kind{Line, Area, Bar, Scatter, Histogram, Pie, Donut, Heatmap, Spectrogram, Candlestick} {
		s := Values("data", []float64{2, 3, 1, 7})
		s.Kind = kind
		if kind == Heatmap || kind == Spectrogram {
			s = Series{Kind: kind, Grid: [][]float64{{1, 2}, {3, 4}}}
		}
		if kind == Candlestick {
			s = Series{Kind: kind, Candles: []Candle{{1, 1, 3, 1, 2}, {2, 2, 4, 1, 1}}}
		}
		c := Chart{Series: []Series{s}}
		if len(c.Table(1, 1)) != 1 {
			t.Fatal(kind)
		}
		var b bytes.Buffer
		if err := c.SVG(&b, 460, 220, goi.Dark()); err != nil || xml.Unmarshal(b.Bytes(), new(any)) != nil || strings.Contains(b.String(), "NaN") {
			t.Fatal(kind, err)
		}
	}
}
func BenchmarkMillion(b *testing.B) {
	data := million()
	x := Axis{Range: Interval{0, 1000000}}
	b.Run("Reduce", func(b *testing.B) {
		buf := make([]Point, 0, 4100)
		b.ReportAllocs()
		for b.Loop() {
			buf = Reduce(buf[:0], data, x, 1000)
		}
	})
	b.Run("Ring", func(b *testing.B) {
		r := NewRing(len(data))
		for _, p := range data {
			r.Push(p)
		}
		buf := make([]Point, 0, len(data))
		b.ReportAllocs()
		for b.Loop() {
			r.Push(Point{})
			buf = r.AppendTo(buf[:0])
		}
	})
	c := Chart{Series: []Series{{Sorted: true, Points: data}}}
	for _, dirty := range []bool{false, true} {
		name := "Warm"
		if dirty {
			name = "Redraw"
		}
		b.Run(name, func(b *testing.B) {
			v := new(View)
			t := goi.Dark()
			v.prepare(c, t, 1086, 380)
			b.ReportAllocs()
			for b.Loop() {
				v.dirty = dirty
				v.prepare(c, t, 1086, 380)
			}
		})
	}
}
