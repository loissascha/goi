package goi

import (
	"math"
	"strings"
)

func (u *UI) textWidth(text string) float32 {
	if text == "" || u.font == nil {
		return 0
	}
	face := u.typeface()
	var width float32
	for line := range strings.SplitSeq(text, "\n") {
		width = max(width, face.width(line, u.scale))
	}
	return width
}

func (u *UI) iconTextWidth(icon *Icon, text string, height, size, gap float32) float32 {
	width := u.textWidth(text)
	if icon != nil && icon.svg != nil {
		width += min(height, positive(size, u.Theme.FontSize))
		if text != "" {
			width += dimension(gap, u.Theme.Gap)
		}
	}
	return width
}

// Measurements are reserved in declaration order and committed when a region
// closes. Use one-based indices: nested layout can reallocate the backing slice.
type measureSlot int

func (u *UI) previous(initial float32) (measureSlot, float32) {
	if u.window == nil {
		return 0, initial
	}
	i := u.measurements
	u.measurements++
	if i == len(u.window.measurements) {
		u.window.measurements = append(u.window.measurements, initial)
	}
	return measureSlot(i + 1), u.window.measurements[i]
}

func (u *UI) record(slot measureSlot, value float32) {
	if slot == 0 {
		return
	}
	old := u.window.measurements[slot-1]
	// Ignore rounding noise from subtracting fractional window coordinates.
	if math.Abs(float64(value-old)) > 0.001 {
		u.window.measurements[slot-1] = value
		u.RequestRedraw()
	}
}

func (u *UI) prefer(width float32) {
	if u.preferred != nil {
		*u.preferred = max(*u.preferred, width)
	}
}

type measuredTrack struct {
	size  ColumnSize
	slot  measureSlot
	width float32
}

// Keep the caller's sizes untouched. Ordinary splits outside measured stacks
// don't need any additional storage.
func (u *UI) measureTracks(n int, sizes []ColumnSize, vertical bool) {
	for i := range n {
		size := Flex(1)
		if sizes != nil {
			size = sizes[i]
		}
		if !size.dynamic && (vertical || u.preferred == nil) {
			continue
		}
		if u.tracks == nil {
			u.tracks = make([]measuredTrack, n)
		}
		t := &u.tracks[i]
		if size.dynamic {
			t.slot, size.value = u.previous(u.Theme.Height)
		}
		t.size = size
	}
}

func (u *UI) trackSize(i int, sizes []ColumnSize) ColumnSize {
	if sizes[i].dynamic {
		return u.tracks[i].size
	}
	return sizes[i]
}

// A measured horizontal group must fit its widest weighted flex child at
// the child's assigned proportion, plus fixed and content-sized siblings.
func (u *UI) finishMeasurements() {
	var width, unit, weights float32
	for i, t := range u.tracks {
		if u.vertical {
			if t.size.dynamic {
				c := &u.children[i]
				u.record(t.slot, max(0, c.y-c.view.box.Y-c.trailingGap))
			}
			continue
		}
		switch {
		case t.size.dynamic:
			u.record(t.slot, t.width)
			width += t.width
		case t.size.flex:
			unit = max(unit, t.width/t.size.value)
			weights += t.size.value
		default:
			width += t.size.value
		}
	}
	if !u.vertical {
		u.prefer(width + unit*weights + float32(len(u.tracks)-1)*u.Theme.Gap)
	}
	u.tracks = nil
}
