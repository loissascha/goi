// Command plots displays a live dashboard and several sample data sets.
package main

import (
	"flag"
	"fmt"
	"github.com/loissascha/goi"
	"github.com/loissascha/goi/plot"
	"log"
	"math"
	"os"
	"runtime/metrics"
	"strconv"
	"strings"
	"time"
)

type dashboard struct {
	charts               []plot.Chart
	views                []plot.View
	rings                [4]*plot.Ring
	last, sample         time.Time
	idle, total, network float64
	tab, mode            int
	status               string
	net                  chan float64
}

func newDashboard() *dashboard {
	d := &dashboard{net: make(chan float64, 1)}
	for i, name := range []string{"Go CPU (%)", "Heap (MiB)", "Network RX (KiB/s)", "Frame time (ms)"} {
		d.rings[i] = plot.NewRing(240)
		d.charts = append(d.charts, plot.Chart{Title: name, X: plot.Axis{Scale: plot.Time, Label: "UTC"}, Series: []plot.Series{{Name: "Last 240 samples", Sorted: true, Kind: plot.Area}}})
	}
	wave := make([]plot.Point, 1_000_000)
	for i := range wave {
		x := float64(i) / 44100
		wave[i] = plot.Point{X: x, Y: math.Sin(x*120) * math.Cos(x*2)}
	}
	wave[345678].Y = 2
	for i := 450000; i < 465000; i++ {
		wave[i].Y = math.NaN()
	}
	d.charts = append(d.charts, plot.Chart{Title: "Waveform", X: plot.Axis{Label: "Seconds"}, Series: []plot.Series{{Name: "1M samples", Sorted: true, Points: wave}, {Name: "Envelope", Right: true, Points: []plot.Point{{X: 0, Y: 1}, {X: 12, Y: 5}, {X: 22, Y: 2}}}}, Notes: []plot.Annotation{{Point: wave[345678], Text: "Spike"}}})
	grid := make([][]float64, 64)
	for i := range grid {
		grid[i] = make([]float64, 160)
		for j := range grid[i] {
			grid[i][j] = math.Cos(float64(i*j) / 320)
		}
	}
	for i, k := range []plot.Kind{plot.Bar, plot.Scatter, plot.Histogram, plot.Pie, plot.Donut, plot.Heatmap, plot.Spectrogram, plot.Candlestick, plot.Line} {
		s := plot.Values("Sample", []float64{1, 2, 4, 8, 16, 32})
		s.Kind = k
		c := plot.Chart{Title: modes[i]}
		switch k {
		case plot.Heatmap, plot.Spectrogram:
			s = plot.Series{Grid: grid, Kind: k}
		case plot.Histogram:
			s = plot.Bins([]float64{1, 1, 1, 2, 2, 2, 3, 3, 4, 5}, 5)
		case plot.Candlestick:
			s = plot.Series{Kind: k, Candles: []plot.Candle{{X: 1, Open: 5, High: 10, Low: 4, Close: 8}, {X: 2, Open: 8, High: 9, Low: 1, Close: 3}, {X: 3, Open: 3, High: 7, Low: 2, Close: 6}}}
		case plot.Line:
			c.Y.Scale = plot.Log
		}
		c.Series = []plot.Series{s}
		d.charts = append(d.charts, c)
	}
	d.views = make([]plot.View, len(d.charts))
	return d
}

var modes = []string{"Bars", "Scatter", "Histogram", "Pie", "Donut", "Heatmap", "Spectrogram", "Candles", "Log"}

func (d *dashboard) sampleData(now time.Time, ms float64) {
	samples := []metrics.Sample{{Name: "/cpu/classes/idle:cpu-seconds"}, {Name: "/cpu/classes/total:cpu-seconds"}, {Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(samples)
	idle, total := samples[0].Value.Float64(), samples[1].Value.Float64()
	cpu, net := math.NaN(), math.NaN()
	if total > d.total {
		cpu = 100 * (1 - (idle-d.idle)/(total-d.total))
	}
	d.idle, d.total = idle, total
	select {
	case rx := <-d.net:
		if d.network > 0 {
			net = (rx - d.network) / now.Sub(d.sample).Seconds() / 1024
		}
		d.network = rx
	default:
	}
	d.sample = now
	for i, v := range []float64{cpu, float64(samples[2].Value.Uint64()) / (1 << 20), net, ms} {
		r := d.rings[i]
		r.Push(plot.Point{X: float64(now.UnixMilli()) / 1000, Y: v})
		s := &d.charts[i].Series[0]
		s.Points = r.AppendTo(s.Points[:0])
		d.views[i].Invalidate()
	}
}
func (d *dashboard) networkReader(done chan struct{}) {
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return
		case <-tick.C:
			b, err := os.ReadFile("/proc/net/dev")
			if err != nil {
				return
			}
			total := 0.
			for line := range strings.SplitSeq(string(b), "\n") {
				if _, rest, ok := strings.Cut(line, ":"); ok {
					fields := strings.Fields(rest)
					if len(fields) > 0 {
						rx, _ := strconv.ParseFloat(fields[0], 64)
						total += rx
					}
				}
			}
			select {
			case d.net <- total:
			default:
			}
		}
	}
}
func (d *dashboard) frame(u *goi.UI) {
	now := u.Now()
	if !d.last.IsZero() && now.Sub(d.sample) >= 250*time.Millisecond {
		d.sampleData(now, float64(now.Sub(d.last))/1e6)
	}
	d.last = now
	u.Tabs("page", []string{"Live dashboard", "Waveform", "Gallery"}, &d.tab)
	if d.tab == 0 {
		u.Label("Runtime CPU updates at GC • Network requires Linux /proc • Gaps mean no reading")
		h := (u.AvailableHeight() - u.Theme.Gap) / 2
		cols := u.Columns(2)
		for i := range 4 {
			d.charts[i].Draw(cols[i%2], strconv.Itoa(i), &d.views[i], h)
		}
		return
	}
	i := 4
	if d.tab == 2 {
		u.Tabs("gallery", modes, &d.mode)
		i = 5 + d.mode
	}
	c, v := d.charts[i], &d.views[i]
	bar := u.Columns(3)
	if bar[0].Button("reset", "Reset") {
		v.Reset()
	}
	for j, ext := range []string{"png", "svg"} {
		if bar[j+1].Button(ext, "Export "+ext) {
			f, err := os.CreateTemp("", "goi-*."+ext)
			if err == nil {
				export := c.PNG
				if j == 1 {
					export = c.SVG
				}
				err = export(f, 1100, 600, u.Theme)
				f.Close()
				d.status = f.Name()
			}
			if err != nil {
				d.status = err.Error()
			}
		}
	}
	u.Label("Drag to pan • Shift-drag for range • Wheel to zoom • " + d.status)
	sel := c.Draw(u, "chart", v, max(130, u.AvailableHeight()-145))
	u.Label(fmt.Sprintf("Selected range %.4g – %.4g", v.Range.Min, v.Range.Max))
	if sel.Valid && sel.Series < len(c.Series) {
		c.Series = c.Series[sel.Series : sel.Series+1]
	}
	for _, row := range c.Table(max(0, sel.Index-1), 3) {
		u.Label(strings.Join(row, "   |   "), u.CaptionStyle())
	}
}
func main() {
	renderer := flag.String("renderer", "", "renderer")
	frames := flag.Int("frames", 0, "close after N frames")
	flag.Parse()
	d := newDashboard()
	done := make(chan struct{})
	defer close(done)
	go d.networkReader(done)
	if err := goi.Run(goi.Options{Title: "Signals • Goi", Width: 1130, Height: 790, Renderer: *renderer, ScreenReader: true}, func(u *goi.UI) {
		d.frame(u)
		if *frames > 0 {
			*frames--
			if *frames == 0 {
				u.Close()
			}
		}
	}); err != nil {
		log.Fatal(err)
	}
}
