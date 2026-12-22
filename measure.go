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

// Flex tracks must all fit their contents at the same width per weight.
type naturalTracks struct {
	reserved, unit, weights float64
}

func (m *naturalTracks) add(size ColumnSize, content float32) {
	switch {
	case size.dynamic:
		m.reserved += float64(content)
	case size.flex:
		m.unit = max(m.unit, float64(content)/float64(size.value))
		m.weights += float64(size.value)
	default:
		m.reserved += float64(size.value)
	}
}

func (m naturalTracks) width(n int, gap float32) float32 {
	return float32(m.reserved + m.unit*m.weights + float64(n-1)*float64(gap))
}

// Labelled strips can resolve Dynamic cells immediately. Measure flex cells
// only when an enclosing layout needs the natural width of the whole strip.
func (u *UI) labelColumn(m *naturalTracks, size ColumnSize, icon *Icon, label string, height, pad float32, fit bool) ColumnSize {
	if !size.explicit && !fit {
		size = Flex(1)
	}
	var content float32
	if !size.explicit || size.dynamic || (size.flex && u.preferred != nil) {
		content = u.iconTextWidth(icon, label, height, 0, 0) + 2*pad
		if !size.explicit {
			size = Fixed(content)
		} else if size.dynamic {
			size.value = content
		}
	}
	if u.preferred != nil {
		m.add(size, content)
	}
	return size
}

func (u *UI) finishMeasurements() {
	var natural naturalTracks
	for i, t := range u.tracks {
		if u.vertical {
			if t.size.dynamic {
				c := &u.children[i]
				u.record(t.slot, max(0, c.y-c.view.box.Y-c.trailingGap))
			}
			continue
		}
		if t.size.dynamic {
			u.record(t.slot, t.width)
		}
		natural.add(t.size, t.width)
	}
	if !u.vertical {
		u.prefer(natural.width(len(u.tracks), u.Theme.Gap))
	}
	u.tracks = nil
}
