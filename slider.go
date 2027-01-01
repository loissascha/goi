package goi

import (
	"math"
	"strconv"
	"strings"
)

type SliderScale uint8

const (
	SliderLinear      SliderScale = iota
	SliderLogarithmic             // Requires a positive lower bound.
	SliderQuadratic               // More precision near the lower bound, including zero.
)

// RangeSlider edits an ordered pair. Space switches the keyboard handle.
// The two pointers must be distinct. DefaultValue resets the active handle.
func (u *UI) RangeSlider(id string, lower, upper *float32, low, high float32, options ...SliderOptions) bool {
	if lower == upper || upper == nil {
		panic("goi: RangeSlider requires two distinct values")
	}
	return u.slider(id, lower, upper, low, high, option(options))
}

type sliderAxis struct {
	low, high float32
	scale     SliderScale
	vertical  bool
	track     Rect
}

func (a sliderAxis) position(v float32) float32 {
	if v <= a.low {
		return 0
	}
	if v >= a.high {
		return 1
	}
	lo, hi, x := float64(a.low), float64(a.high), float64(v)
	t := (x - lo) / (hi - lo)
	switch a.scale {
	case SliderLogarithmic:
		t = math.Log(x/lo) / math.Log(hi/lo)
	case SliderQuadratic:
		t = math.Sqrt(t)
	}
	return float32(t)
}
func (a sliderAxis) value(t float32) float32 {
	if t <= 0 {
		return a.low
	}
	if t >= 1 {
		return a.high
	}
	lo, hi, x := float64(a.low), float64(a.high), float64(t)
	switch a.scale {
	case SliderLogarithmic:
		return float32(lo * math.Pow(hi/lo, x))
	case SliderQuadratic:
		x *= x
	}
	return float32(lo + (hi-lo)*x)
}
func (a sliderAxis) length() float32 {
	if a.vertical {
		return a.track.H
	}
	return a.track.W
}
func (a sliderAxis) pointer(e action) float32 {
	if a.vertical {
		return 1 - (e.y-a.track.Y)/a.track.H
	}
	return (e.x - a.track.X) / a.track.W
}
func (a sliderAxis) segment(from, to float32) Rect {
	b := a.track
	if a.vertical {
		b.Y += b.H * (1 - max(from, to))
		b.H *= absSlider(to - from)
	} else {
		b.X += b.W * min(from, to)
		b.W *= absSlider(to - from)
	}
	return b
}
func absSlider(x float32) float32 { return max(x, -x) }
func (a sliderAxis) at(t, w, h float32) Rect {
	b := a.segment(t, t)
	if a.vertical {
		w, h = h, w
	}
	return Rect{X: b.X + (b.W-w)/2, Y: b.Y + (b.H-h)/2, W: w, H: h}
}

func (a sliderAxis) snap(t float32, o SliderOptions) float32 {
	v := a.value(t)
	if o.Step > 0 && v > a.low && v < a.high {
		step := float64(o.Step)
		v = float32(float64(a.low) + math.Round((float64(v)-float64(a.low))/step)*step)
	}
	dist := float32(6)
	for _, p := range o.SnapPoints {
		if p >= a.low && p <= a.high {
			if px := absSlider(a.position(p)-t) * a.length(); px <= dist {
				v, dist = p, px
			}
		}
	}
	return v
}

func (u *UI) slider(local string, lower, upper *float32, low, high float32, o SliderOptions) bool {
	id := u.widgetID(local)
	style := styled(u.styles().Slider, []SliderStyle{o.Style})
	count := 1
	if upper != nil {
		count = 2
	}
	height := u.Theme.Height
	if o.Vertical {
		height = positive(o.Height, 160)
	}
	b := u.next(height)
	var label Rect
	if o.Editable {
		if o.Vertical || b.W < 100+float32(count)*80 {
			label = u.next(u.Theme.Height)
		} else {
			label = b
			label.W = float32(count) * 86
			label.X += b.W - label.W
			b.W -= label.W + u.Theme.Gap
		}
	}
	n := len(u.targets)
	if u.semantics != nil {
		u.semanticControl(id, "slider", "", b)
	}
	events := u.control(id, b, false)
	if !(high > low) || math.IsInf(float64(low), 0) || math.IsInf(float64(high), 0) {
		return false
	}
	if len(u.targets) > n {
		u.targets[n].slider = true
		u.targets[n].remoteAdjust = true
		u.targets[n].rangeSlider = count == 2
		if o.Vertical {
			u.targets[n].canvas.Cursor = CursorResizeVertical
		}
	}
	if o.Scale == SliderLogarithmic && low <= 0 {
		panic("goi: logarithmic slider requires low > 0")
	}
	area := b
	if o.ShowValue && !o.Editable {
		label = b
		if o.Vertical {
			label.H = min(u.Theme.Height, b.H/3)
			label.Y += b.H - label.H
			area.H -= label.H
		} else {
			label.W = min(70*float32(count), b.W/3)
			label.X += b.W - label.W
			area.W -= label.W
		}
	}
	length, cross := area.W, area.H
	if o.Vertical {
		length, cross = cross, length
	}
	w, h := min(length, positive(style.ThumbWidth, 8)), min(cross, positive(style.ThumbHeight, 14))
	pad, thickness := max(10, w/2), min(cross, positive(style.TrackHeight, 4))
	track := Rect{X: area.X + pad, Y: area.Y + (area.H-thickness)/2, W: max(0, length-2*pad), H: thickness}
	if o.Vertical {
		track = Rect{X: area.X + (area.W-thickness)/2, Y: area.Y + pad, W: thickness, H: max(0, length-2*pad)}
	}
	a := sliderAxis{low, high, o.Scale, o.Vertical, track}
	v := [2]float32{*lower, high}
	if upper != nil {
		v[1] = *upper
	}
	before := v
	if u.semantics != nil && count == 1 && u.semantics.applied.id == id {
		if raw, ok := strings.CutPrefix(u.semantics.applied.action, "value:"); ok {
			value, _ := strconv.ParseFloat(raw, 32)
			v[0] = a.snap(a.position(float32(value)), o)
		}
	}
	if v[1] != v[1] {
		v[1] = high
	}
	if v[0] != v[0] {
		v[0] = low
	}
	v[1] = max(low, min(high, v[1]))
	v[0] = max(low, min(v[1], v[0]))
	active := 0
	if upper != nil && u.input.rangeUpper[id] {
		active = 1
	}
	if !u.disabled {
		for _, e := range events {
			active = a.edit(u, id, &v, count, active, o, e)
		}
		if count == 2 {
			if u.input.rangeUpper == nil {
				u.input.rangeUpper = map[string]bool{}
			}
			u.input.rangeUpper[id] = active == 1
		}
	}
	if o.Editable {
		field := u.child(label.X, label.Y, label.W, label.Y+label.H, u.view)
		parts := field.Columns(count)
		for j := range count {
			key := local + "/value"
			if j == 1 {
				key = local + "/upper"
			}
			lo, hi := sliderBounds(v, j, low, high)
			parts[j].FloatField(key, &v[j], lo, hi, FloatFieldOptions{Step: o.Step, Format: o.Format, HideButtons: true, Style: TextFieldStyle{Padding: 5}})
			if flags := u.edits[u.widgetID(key)]; flags != 0 {
				u.editEvent(id, flags)
			}
		}
		field.finishColumns()
	} else if o.ShowValue {
		format := o.Format
		if format == nil {
			format = func(v float32) string { return strconv.FormatFloat(float64(v), 'f', -1, 32) }
		}
		text := format(v[0])
		if count == 2 {
			text += " – " + format(v[1])
		}
		u.alignedLabel(inset(label, 4), text, u.Theme.Text, AlignRight)
	}
	if a.length() > 0 && cross > 0 {
		a.draw(u, id, v, count, active, w, h, pad, cross, o, style)
	}
	*lower = v[0]
	if upper != nil {
		*upper = v[1]
	}
	if u.semantics != nil {
		node := u.semantics.find(id)
		node.Value = strconv.FormatFloat(float64(v[0]), 'f', -1, 32)
		if count == 2 {
			node.Value += " – " + strconv.FormatFloat(float64(v[1]), 'f', -1, 32)
		} else {
			node.Minimum, node.Maximum, node.Current, node.Step = float64(low), float64(high), float64(v[0]), float64(o.Step)
		}
	}
	return u.markChanged(id, v != before)
}

func sliderBounds(v [2]float32, j int, low, high float32) (float32, float32) {
	if j == 0 {
		return low, v[1]
	}
	return v[0], high
}

func (a sliderAxis) edit(u *UI, id string, v *[2]float32, count, j int, o SliderOptions, e action) int {
	i := u.input
	if edit := e.sliderEdit; edit != nil {
		switch {
		case e.press:
			edit.start = *v
			u.editEvent(id, editStarted)
		case e.cancel:
			if count == 2 {
				v[1] = max(a.low, min(a.high, edit.start[1]))
			}
			v[0] = max(a.low, min(v[1], edit.start[0]))
			u.editEvent(id, editCanceled)
		default:
			u.editEvent(id, editCommitted)
		}
		return j
	}
	horizontal := e.key == keyLeft || e.key == keyRight
	if e.dpad && horizontal == a.vertical {
		// The perpendicular axis selects a range handle without changing it.
		if count == 2 {
			if e.key == keyUp || e.key == keyRight {
				return 1
			}
			return 0
		}
		return j
	}
	if e.cancel {
		if i.sliderID == id {
			*v = i.sliderStart
			i.sliderID = ""
			u.editEvent(id, editCanceled)
		}
		return j
	}
	fine := e.mods.Shift() || e.shift
	if e.drag {
		if a.length() <= 0 {
			if e.release && i.sliderID == id {
				i.sliderID = ""
				u.editEvent(id, editCommitted)
			}
			return j
		}
		t := a.pointer(e)
		if e.press {
			if count == 2 {
				mid := (a.position(v[0]) + a.position(v[1])) / 2
				if t < mid {
					j = 0
				} else if t > mid {
					j = 1
				}
			}
			i.sliderID, i.sliderStart = id, *v
			i.sliderPos, i.sliderPointer = a.position(v[j]), t
			i.sliderRelative = false
			u.editEvent(id, editStarted)
		}
		if i.sliderID != id {
			return j
		}
		if count == 2 && i.sliderStart[0] == i.sliderStart[1] && v[0] == v[1] {
			if t > i.sliderPointer {
				j = 1
			} else if t < i.sliderPointer {
				j = 0
			}
		}
		if fine || i.sliderRelative {
			delta := t - i.sliderPointer
			if fine {
				delta *= .1
			}
			i.sliderPos = min(1, max(0, i.sliderPos+delta))
			i.sliderRelative = true
		} else {
			i.sliderPos = t
		}
		i.sliderPointer = t
		if fine && o.Step <= 0 {
			v[j] = a.value(i.sliderPos)
		} else {
			v[j] = a.snap(i.sliderPos, o)
		}
		if e.release {
			if e.double && o.DefaultValue != nil {
				v[j] = *o.DefaultValue
			}
			i.sliderID = ""
			u.editEvent(id, editCommitted)
		}
	} else {
		switch e.key {
		case keySpace:
			if count == 2 && i.sliderID != id {
				return 1 - j
			}
			return j
		case keyHome:
			v[j] = a.low
		case keyEnd:
			v[j] = a.high
		case keyLeft, keyDown, keyRight, keyUp:
			sign := float32(1)
			if e.key == keyLeft || e.key == keyDown {
				sign = -1
			}
			if o.Step > 0 {
				v[j] += sign * o.Step
			} else {
				if fine {
					sign *= .1
				}
				v[j] = a.value(a.position(v[j]) + sign*.01)
			}
		default:
			return j
		}
		if !e.dpad && i.sliderID != id {
			u.editEvent(id, editStarted|editCommitted)
		}
	}
	lo, hi := sliderBounds(*v, j, a.low, a.high)
	v[j] = max(lo, min(hi, v[j]))
	return j
}

func (a sliderAxis) draw(u *UI, id string, v [2]float32, count, active int, w, h, pad, cross float32, o SliderOptions, s SliderStyle) {
	u.paintBox(a.track, paintOr(s.Track, Solid(u.Theme.Muted)), 0)
	start, end := float32(0), a.position(v[0])
	if count == 2 {
		start, end = end, a.position(v[1])
	} else if o.Bipolar {
		start = a.position(0)
	}
	u.paintBox(a.segment(start, end), paintOr(s.FilledTrack, Solid(u.Theme.Accent)), 0)
	tick := func(p float32) { u.fill(a.at(a.position(p), 1, min(h, 10)), u.Theme.Muted) }
	if o.Bipolar && a.low < 0 && a.high > 0 {
		tick(0)
	}
	if o.ShowTicks {
		n := (a.high - a.low) / o.Step
		if o.Step > 0 && n <= min(512, a.length()/2) {
			for j := 1; float32(j) < n; j++ {
				tick(a.low + float32(j)*o.Step)
			}
		}
		for _, p := range o.SnapPoints {
			if p >= a.low && p <= a.high {
				tick(p)
			}
		}
	}
	for k := count - 1; k >= 0; k-- {
		j := (active + k) % count
		c := colorOr(s.Thumb, u.Theme.Text)
		if count == 2 && j == active && u.input.focus == id {
			c = u.Theme.Accent
		}
		width, height := w, h
		if edit := u.input.remoteSlider; edit != nil && edit.id == id && j == active {
			width, height = min(2*pad, w+6), min(cross, h+6)
			c = u.Theme.focusColor()
		}
		u.rounded(a.at(a.position(v[j]), width, height), s.ThumbRadius, c)
	}
}
