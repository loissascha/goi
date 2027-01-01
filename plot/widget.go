package plot

import (
	"fmt"
	"image"
	"math"
	"sort"
	"strings"

	"github.com/loissascha/goi"
)

type Selection struct {
	Series, Index int
	Point         Point
	Valid         bool
}

// View belongs to one chart. Call Invalidate after changing data or labels
// in place. Zoom and Reset invalidate the display automatically.
type View struct {
	X          Interval
	Selected   Selection
	Range      Interval
	cached     frame
	title      string
	theme      goi.Theme
	background surface
	layer      surface
	image      *goi.DynamicImage
	scratch    []Point
	start      float64
	selecting  bool
	dirty      bool
	staticKey  string
	keyboard   bool
}

func (v *View) Invalidate() { v.dirty = true }
func (v *View) Reset() {
	v.X = Interval{}
	v.Range = Interval{}
	v.Selected = Selection{}
	v.Invalidate()
}
func (v *View) Zoom(x Axis, center, factor float64) {
	if !(factor > 0 && finite(factor)) {
		return
	}
	a := x.at(center - center/factor)
	b := x.at(center + (1-center)/factor)
	if r := (Interval{a, b}); r.valid() {
		v.X = r
		v.Invalidate()
	}
}
func (v *View) pan(x Axis, delta float64) {
	if r := (Interval{x.at(delta), x.at(delta + 1)}); r.valid() {
		v.X = r
		v.Invalidate()
	}
}
func (c Chart) Nearest(x float64) Selection {
	best := math.Inf(1)
	var out Selection
	for i, s := range c.Series {
		visit := func(j int) {
			p := s.Points[j]
			if d := math.Abs(p.X - x); finite(p.Y) && d < best {
				out = Selection{i, j, p, true}
				best = d
			}
		}
		if !s.Sorted {
			for j := range s.Points {
				visit(j)
			}
			continue
		}
		at := sort.Search(len(s.Points), func(j int) bool { return s.Points[j].X >= x })
		for j := at; j < len(s.Points); j++ {
			visit(j)
			if finite(s.Points[j].Y) {
				break
			}
		}
		for j := at - 1; j >= 0; j-- {
			visit(j)
			if finite(s.Points[j].Y) {
				break
			}
		}
	}
	return out
}

// Compare the closest original samples of each series in screen space.
func (c Chart) pick(f frame, x, y float64) Selection {
	best := math.Inf(1)
	var out Selection
	for i, s := range c.Series {
		axis := f.y
		if s.Right {
			axis = f.right
		}
		sel := (Chart{Series: c.Series[i : i+1]}).Nearest(x)
		if !sel.Valid {
			continue
		}
		dx := (f.x.fraction(sel.Point.X) - f.x.fraction(x)) * float64(f.plot.Dx())
		dy := (axis.fraction(sel.Point.Y) - y) * float64(f.plot.Dy())
		if dist := dx*dx + dy*dy; dist < best {
			best = dist
			sel.Series = i
			out = sel
		}
	}
	return out
}

// Table produces a textual alternative without copying offscreen rows.
// Candles use OHLC order. Grids return one row per cell, left to right.
func (c Chart) Table(start, count int) [][]string {
	var rows [][]string
	for _, s := range c.Series {
		if len(rows) >= count {
			break
		}
		if len(s.Candles) > 0 {
			for j := max(0, start); j < len(s.Candles) && len(rows) < count; j++ {
				v := s.Candles[j]
				rows = append(rows, []string{s.Name, c.X.label(v.X), fmt.Sprintf("O %g H %g L %g C %g", v.Open, v.High, v.Low, v.Close)})
			}
			start = max(0, start-len(s.Candles))
			continue
		}
		if len(s.Grid) > 0 {
			for j, row := range s.Grid {
				if len(rows) >= count {
					break
				}
				for k := max(0, start); k < len(row) && len(rows) < count; k++ {
					rows = append(rows, []string{s.Name, fmt.Sprintf("(%d, %d)", k, j), fmt.Sprint(row[k])})
				}
				start = max(0, start-len(row))
			}
			continue
		}
		for j := max(start, 0); j < len(s.Points) && len(rows) < count; j++ {
			p := s.Points[j]
			axis := c.Y
			if s.Right {
				axis = c.Right
			}
			rows = append(rows, []string{s.Name, c.X.label(p.X), axis.label(p.Y)})
		}
		start = max(0, start-len(s.Points))
		if len(rows) >= count {
			break
		}
	}
	return rows
}
func (c Chart) summary(s Selection) string {
	if s.Valid && s.Series >= 0 && s.Series < len(c.Series) {
		series := c.Series[s.Series]
		axis := c.Y
		if series.Right {
			axis = c.Right
		}
		return fmt.Sprintf("%s: %s, %s", series.Name, c.X.label(s.Point.X), axis.label(s.Point.Y))
	}
	var b strings.Builder
	for _, series := range c.Series {
		fmt.Fprintf(&b, "%s: %d samples. ", series.Name, len(series.Points)+len(series.Candles)+len(series.Grid))
	}
	return b.String()
}

// Plot is a convenience for a single ordered line.
func Plot(u *goi.UI, id string, points []Point, v *View, height float32) Selection {
	return (Chart{Title: id, Series: []Series{{Name: id, Points: points, Sorted: true}}}).Draw(u, id, v, height)
}

func (v *View) prepare(c Chart, t goi.Theme, w, h int) {
	if v.image != nil && !v.dirty && v.theme == t && v.cached.width == w && v.cached.height == h && v.title == c.Title {
		return
	}
	if v.X.valid() {
		c.X.Range = v.X
	}
	f := c.frame(w, h)
	if v.image == nil || v.cached.width != w || v.cached.height != h {
		v.background.img = image.NewNRGBA(image.Rect(0, 0, w, h))
		v.layer.img = image.NewNRGBA(image.Rect(0, 0, w, h))
		v.image = goi.NewDynamicImage(v.layer.img)
	}
	var key strings.Builder
	for i, s := range c.Series {
		fmt.Fprintf(&key, "%q%v", s.Name, s.ink(i))
	}
	sameAxis := func(a, b Axis) bool {
		return a.Format == nil && b.Format == nil && a.Range == b.Range && a.Scale == b.Scale && a.Label == b.Label
	}
	old := v.cached
	if old.plot != f.plot || old.radial != f.radial || old.second != f.second || v.title != c.Title || v.theme != t || v.staticKey != key.String() || !sameAxis(old.x, f.x) || !sameAxis(old.y, f.y) || !sameAxis(old.right, f.right) {
		f.background(&v.background, c, t)
		v.staticKey = key.String()
	}
	copy(v.layer.img.Pix, v.background.img.Pix)
	v.scratch = f.draw(&v.layer, c, t, v.scratch[:0])
	v.image.MarkDirty()
	v.cached, v.theme, v.title, v.dirty = f, t, c.Title, false
}

// Draw supports wheel/pinch zoom, drag pan, Shift-drag range, double-click
// reset, Left/Right sample stepping, Shift+Left/Right range selection,
// Up/Down zoom and Home to reset.
func (c Chart) Draw(u *goi.UI, id string, v *View, height float32) Selection {
	s := u.Widget(id, height, func(w goi.WidgetContext) error {
		b := w.Bounds
		width, h := max(160, int(b.W)), max(110, int(b.H))
		if !validSize(width, h) {
			return fmt.Errorf("plot: invalid display bounds")
		}
		v.prepare(c, w.Theme, width, h)
		if err := w.UI.DrawImage(v.image, b, goi.ImageStretch); err != nil {
			return err
		}
		f := v.cached
		sx, sy := b.W/float32(width), b.H/float32(h)
		x0, y0 := b.X+float32(f.plot.Min.X)*sx, b.Y+float32(f.plot.Min.Y)*sy
		pw, ph := float32(f.plot.Dx())*sx, float32(f.plot.Dy())*sy
		if v.Range.valid() {
			a, z := float32(clamp(f.x.fraction(v.Range.Min), 0, 1)), float32(clamp(f.x.fraction(v.Range.Max), 0, 1))
			k := w.Theme.Accent
			k.A = 55
			_ = w.UI.DrawRect(goi.Rect{X: x0 + pw*a, Y: y0, W: pw * (z - a), H: ph}, k)
		}
		sel := v.Selected
		if w.Hovered && !v.keyboard && !f.radial && pw > 0 && ph > 0 {
			sel = c.pick(f, f.x.at(float64((b.X+w.Pointer.X-x0)/pw)), 1-float64((b.Y+w.Pointer.Y-y0)/ph))
		}
		if sel.Valid && sel.Series >= 0 && sel.Series < len(c.Series) && !f.radial {
			axis := f.y
			if c.Series[sel.Series].Right {
				axis = f.right
			}
			x, y := f.x.fraction(sel.Point.X), axis.fraction(sel.Point.Y)
			if x >= 0 && x <= 1 && y >= 0 && y <= 1 {
				xx, yy := x0+float32(x)*pw, y0+(1-float32(y))*ph
				_ = w.UI.DrawRect(goi.Rect{X: xx, Y: y0, W: 1, H: ph}, w.Theme.Muted)
				_ = w.UI.DrawRect(goi.Rect{X: x0, Y: yy, W: pw, H: 1}, w.Theme.Muted)
				r := goi.Rect{X: max(b.X, min(b.X+b.W-225, xx+5)), Y: max(b.Y, yy-28), W: min(225, b.W), H: 24}
				_ = w.UI.DrawRect(r, w.Theme.Hover)
				_ = w.UI.DrawText(c.summary(sel), r, goi.LabelStyle{FontSize: 12})
			}
		}
		if w.Focused {
			return w.UI.DrawBorder(b, w.Theme.Accent, 1)
		}
		return nil
	}, goi.CanvasOptions{CaptureWheel: true})
	f := v.cached
	if !s.Disabled && s.Bounds.W > 0 && f.width > 0 && !f.radial {
		p := s.Pointer
		if p.DeltaX != 0 || p.DeltaY != 0 || p.JustPressed(goi.LeftButton) {
			v.keyboard = false
		}
		fraction := func(x float32) float64 {
			return clamp((float64(x/s.Bounds.W)*float64(f.width)-float64(f.plot.Min.X))/float64(f.plot.Dx()), 0, 1)
		}
		x := f.x.at(fraction(p.X))
		if p.WheelY != 0 {
			v.Zoom(f.x, fraction(p.WheelAt.X), math.Exp2(clamp(-float64(p.WheelY)/180, -4, 4)))
		}
		if p.JustPressed(goi.LeftButton) {
			v.start = x
			v.selecting = p.Modifiers.Shift()
		}
		if v.selecting && (p.Held || p.JustReleased(goi.LeftButton)) {
			v.Range = Interval{min(x, v.start), max(x, v.start)}
		} else if p.Held && p.DeltaX != 0 {
			v.pan(f.x, -float64(p.DeltaX/s.Bounds.W)*float64(f.width)/float64(f.plot.Dx()))
		}
		if s.Clicked && p.JustReleased(goi.LeftButton) && !v.selecting && s.Hovered && s.Bounds.H > 0 {
			v.Selected = c.pick(f, x, 1-(float64(p.Y/s.Bounds.H)*float64(f.height)-float64(f.plot.Min.Y))/float64(f.plot.Dy()))
		}
		if s.DoubleClicked {
			v.Reset()
		}
		if s.Focused {
			for _, e := range u.KeyEvents() {
				if !e.Down {
					continue
				}
				switch e.Key {
				case goi.KeyHome:
					v.Reset()
				case goi.KeyUp:
					v.Zoom(f.x, .5, 1.25)
				case goi.KeyDown:
					v.Zoom(f.x, .5, .8)
				case goi.KeyLeft, goi.KeyRight, goi.KeyEnter:
					v.keyboard = true
					if !v.Selected.Valid || v.Selected.Series < 0 || v.Selected.Series >= len(c.Series) {
						v.Selected = c.Nearest(f.x.Range.Min)
						continue
					}
					i := v.Selected.Series
					points := c.Series[i].Points
					step := 1
					if e.Key == goi.KeyLeft {
						step = -1
					}
					for j := v.Selected.Index + step; j >= 0 && j < len(points); j += step {
						if finite(points[j].Y) {
							if e.Modifiers.Shift() {
								if !v.selecting {
									v.start = v.Selected.Point.X
								}
								v.Range = Interval{min(v.start, points[j].X), max(v.start, points[j].X)}
							}
							v.selecting = e.Modifiers.Shift()
							v.Selected = Selection{i, j, points[j], true}
							if rel := f.x.fraction(points[j].X); rel < 0 || rel > 1 {
								v.pan(f.x, rel-.5)
							}
							break
						}
					}
				}
			}
		}
		if v.dirty || s.Clicked || p.Held || s.Focused && len(u.KeyEvents()) > 0 {
			u.RequestRedraw()
		}
	}
	name := c.Title
	if name == "" {
		name = id
	}
	u.Describe(id, goi.Accessible{Name: name, Description: "Left and right select samples. Up and down zoom. Home resets.", Value: c.summary(v.Selected), Role: goi.RoleButton})
	return v.Selected
}
