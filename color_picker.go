package goi

import (
	"fmt"
	"math"
)

// ColorPicker edits the four straight-alpha channels of value. It returns
// true when the color changes. IDs under id+"/" belong to the channel rows.
func (u *UI) ColorPicker(id string, value *Color) bool {
	if !u.valid() || !u.reserve(id) {
		return false
	}
	before := *value
	preview := u.next(u.Theme.Height)
	channels := []*uint8{&value.R, &value.G, &value.B, &value.A}
	for j, name := range []string{"R", "G", "B", "A"} {
		b := u.next(u.Theme.Height)
		targetIndex := len(u.targets)
		events := u.control(id+"/"+name, b, false)
		if len(u.targets) > targetIndex {
			u.targets[targetIndex].slider = true
		}
		track := Rect{X: b.X + 34, Y: b.Y + b.H/2 - 4, W: b.W - 88, H: 8}
		channel := channels[j]
		n := int(*channel)
		for _, e := range events {
			switch {
			case e.drag && track.W > 0:
				n = int(math.Round(float64((e.x - track.X) * 255 / track.W)))
			case e.key == keyLeft:
				n--
			case e.key == keyRight:
				n++
			case e.key == keyHome:
				n = 0
			case e.key == keyEnd:
				n = 255
			}
			n = min(255, max(0, n))
		}
		*channel = uint8(n)
		u.label(inset(b, 10), name, u.Theme.Text, 0)
		if track.W <= 0 {
			continue
		}
		tint := u.Theme.Muted
		switch j {
		case 0:
			tint = Color{R: 235, G: 104, B: 104, A: 255}
		case 1:
			tint = Color{R: 92, G: 196, B: 130, A: 255}
		case 2:
			tint = Color{R: 99, G: 156, B: 245, A: 255}
		}
		u.fill(track, u.Theme.Background)
		track.W *= float32(n) / 255
		u.fill(track, tint)
		u.fill(Rect{X: track.X + track.W - 3, Y: track.Y - 4, W: 6, H: 16}, u.Theme.Text)
		u.label(Rect{X: b.X + b.W - 42, Y: b.Y, W: 40, H: b.H}, fmt.Sprint(n), u.Theme.Text, 0)
	}
	// Show translucent colors against both a dark and a light surface.
	swatch := preview
	swatch.W = min(preview.W/2, max(0, preview.W-120))
	half := swatch
	half.W /= 2
	u.fill(half, Color{A: 255})
	half.X += half.W
	u.fill(half, Color{R: 255, G: 255, B: 255, A: 255})
	u.fill(swatch, *value)
	preview.X += swatch.W + 8
	preview.W -= swatch.W + 8
	u.label(preview, fmt.Sprintf("#%02X%02X%02X%02X", value.R, value.G, value.B, value.A), u.Theme.Text, 0)
	return before != *value
}
