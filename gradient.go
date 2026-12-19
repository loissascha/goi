package goi

import (
	"fmt"
	"slices"
	"sort"
)

type GradientStop struct {
	Position float32
	Color    Color
}

// Gradient stores stops sorted by Position in [0,1]. Equal positions make
// a hard transition. Colors interpolate in straight RGBA channels.
type Gradient []GradientStop

func (g Gradient) Sample(t float32) Color {
	if len(g) == 0 {
		return Color{}
	}
	j := sort.Search(len(g), func(i int) bool { return g[i].Position > t })
	if j == 0 {
		return g[0].Color
	}
	a := g[j-1]
	if j == len(g) {
		return a.Color
	}
	b := g[j]
	f := (t - a.Position) / (b.Position - a.Position)
	mix := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*f + .5) }
	return Color{R: mix(a.Color.R, b.Color.R), G: mix(a.Color.G, b.Color.G), B: mix(a.Color.B, b.Color.B), A: mix(a.Color.A, b.Color.A)}
}

// DrawGradient fills window-relative canvas bounds from left to right.
func (u *UI) DrawGradient(g Gradient, b Rect) error {
	if !u.canDraw() {
		return fmt.Errorf("goi: expired UI")
	}
	if len(g) == 0 || b.W <= 0 || b.H <= 0 {
		return nil
	}
	x, c := b.X, g[0].Color
	for j := 0; j <= len(g); j++ {
		right, next := b.X+b.W, c
		if j < len(g) {
			right, next = b.X+b.W*g[j].Position, g[j].Color
		}
		if right > x {
			a, z := floatColor(c), floatColor(next)
			v := []Vertex{
				{Position: Point{X: x, Y: b.Y}, Color: a}, {Position: Point{X: right, Y: b.Y}, Color: z},
				{Position: Point{X: right, Y: b.Y + b.H}, Color: z}, {Position: Point{X: x, Y: b.Y + b.H}, Color: a},
			}
			if err := u.r.RenderGeometry(nil, v, []int32{0, 1, 2, 0, 2, 3}); err != nil {
				return err
			}
		}
		x, c = right, next
	}
	return nil
}

// GradientEditor edits a sorted gradient of at least two stops. Drag a
// marker, double-click to insert, Delete to remove, or use the controls below.
func (u *UI) GradientEditor(id string, g *Gradient, selected *int) bool {
	if len(*g) < 2 {
		return false
	}
	key := u.widgetID(id)
	b := u.next(u.Theme.Height + 16)
	n := len(u.targets)
	events := u.control(key, b, false)
	if len(u.targets) > n {
		u.targets[n].slider = true
	}
	track := inset(b, 8)
	track.H -= 16
	j := min(len(*g)-1, max(0, *selected))
	changed := false
	move := func(t float32) {
		lo, hi := float32(0), float32(1)
		if j > 0 {
			lo = (*g)[j-1].Position
		}
		if j+1 < len(*g) {
			hi = (*g)[j+1].Position
		}
		stop := &(*g)[j]
		old := stop.Position
		stop.Position = min(hi, max(lo, t))
		changed = changed || old != stop.Position
	}
	insert := func(t float32) {
		j = sort.Search(len(*g), func(k int) bool { return (*g)[k].Position > t })
		*g = slices.Insert(*g, j, GradientStop{t, g.Sample(t)})
		changed = true
	}
	remove := func() {
		if len(*g) <= 2 {
			return
		}
		*g = slices.Delete(*g, j, j+1)
		j = min(j, len(*g)-1)
		changed = true
	}
	i := u.input
	for _, e := range events {
		t := max(0, min(1, (e.x-track.X)/max(1, track.W)))
		switch {
		case e.press:
			for k, stop := range *g {
				if absSlider(stop.Position-t) < absSlider((*g)[j].Position-t) {
					j = k
				}
			}
			i.sliderID, i.sliderStart[0], i.sliderStart[1] = key, (*g)[j].Position, e.x
			u.editEvent(key, editStarted)
		case e.cancel && i.sliderID == key:
			move(i.sliderStart[0])
			i.sliderID = ""
			u.editEvent(key, editCanceled)
		case e.drag && i.sliderID == key:
			if absSlider(e.x-i.sliderStart[1]) > 2 || (*g)[j].Position != i.sliderStart[0] {
				move(t)
			}
			if e.release {
				if e.double {
					insert(t)
				}
				i.sliderID = ""
				u.editEvent(key, editCommitted)
			}
		case e.key == keyDelete:
			remove()
		case e.key == keyLeft:
			move((*g)[j].Position - .01)
		case e.key == keyRight:
			move((*g)[j].Position + .01)
		case e.key == keyUp:
			j = max(0, j-1)
		case e.key == keyDown:
			j = min(len(*g)-1, j+1)
		}
	}
	parts := u.Split(Flex(1), Fixed(52), Fixed(52))
	if parts[1].Button(id+"/add", "+") {
		left, right := float32(0), float32(1)
		for k := 1; k < len(*g); k++ {
			if k == 1 || (*g)[k].Position-(*g)[k-1].Position > right-left {
				left, right = (*g)[k-1].Position, (*g)[k].Position
			}
		}
		insert((left + right) / 2)
	}
	parts[2].Disabled(len(*g) <= 2, func(v *UI) {
		if v.Button(id+"/remove", "−") {
			remove()
		}
	})
	if parts[0].ColorPicker(id+"/color", &(*g)[j].Color, ColorPickerOptions{Mode: ColorPickerCompact}) {
		changed = true
	}
	u.finishColumns()
	*selected = j
	stops := *g
	u.canvas(track, func(_ *Renderer, b Rect) error { return u.DrawGradient(stops, b) })
	for k, stop := range stops {
		marker := Rect{X: track.X + track.W*stop.Position - 7, Y: track.Y + track.H - 3, W: 14, H: 16}
		u.rounded(marker, 3, stop.Color)
		c := u.Theme.Muted
		if k == j {
			c = u.Theme.Text
		}
		u.border(marker, 3, 2, c)
	}
	u.focusMark(key, b)
	return u.markChanged(key, changed)
}
