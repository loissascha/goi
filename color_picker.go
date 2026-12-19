package goi

import (
	"fmt"
	"math"
)

type ColorPickerMode uint8

const (
	ColorPickerSliders ColorPickerMode = iota
	ColorPickerExpanded
	ColorPickerCompact
)

type ColorPickerShape uint8

const (
	ColorWheel ColorPickerShape = iota
	ColorSquare
)

type ColorFormat uint8

const (
	ColorHEX ColorFormat = iota
	ColorRGB
	ColorHSV
	ColorHSL
)

type ColorPickerOptions struct {
	HideAlpha, EditHex bool
	PreviewHeight      float32
	Mode               ColorPickerMode
	Shape              ColorPickerShape
	Format             ColorFormat // Initial input tab.
	HideValue          bool        // Show only the swatch in compact mode.
	PickerSize         float32     // Preferred wheel or square side in logical units.
	Palette            []Color
}

// ColorPicker edits a straight-alpha color and returns true for each live
// change, including restoration on Escape. By default the preview opens a
// wheel above the channel sliders. Reserve IDs under id+"/" for the picker.
func (u *UI) ColorPicker(id string, value *Color, options ...ColorPickerOptions) bool {
	o := option(options)
	keyID := u.widgetID(id)
	if !u.valid() || !u.reserve(keyID) {
		return false
	}
	before := *value
	p := u.pickerState(keyID, before, o.Format)
	if o.Mode == ColorPickerExpanded {
		u.colorEditor(id, p, o)
		*value = p.last
		return u.markChanged(keyID, before != *value)
	}
	preview := u.next(positive(o.PreviewHeight, u.Theme.Height))
	open := activated(u.input.actions[keyID])
	if o.Mode != ColorPickerCompact {
		open = u.colorSliders(id, keyID, value, o, p) || open
		p.sync(*value)
	}
	if !u.disabled {
		box := u.visible(preview)
		u.targets = append(u.targets, target{id: keyID, box: box, full: preview, parent: u.view, skipTab: o.Mode != ColorPickerCompact})
		if u.focusRequest == keyID && u.canFocus() {
			u.setFocus(keyID)
		}
		u.colorOverlay(id, keyID, preview, p, o, open)
	}
	*value = p.last
	swatch := preview
	if !(o.Mode == ColorPickerCompact && o.HideValue) && preview.W >= 145 {
		swatch.W = min(preview.W/2, preview.W-120)
		label := preview
		label.X += swatch.W + 8
		label.W -= swatch.W + 8
		u.label(label, pickerHex(*value, o.HideAlpha), u.Theme.Text, 0)
	}
	u.paintSwatch(keyID, swatch, *value)
	return u.markChanged(keyID, before != *value)
}

func (u *UI) colorSliders(id, keyID string, value *Color, o ColorPickerOptions, p *pickerState) bool {
	open := false
	channels := []*uint8{&value.R, &value.G, &value.B, &value.A}
	for j, name := range []string{"R", "G", "B", "A"} {
		if o.HideAlpha && j == 3 {
			break
		}
		b := u.next(u.Theme.Height)
		targetIndex := len(u.targets)
		events := u.control(keyID+"/"+name, b, false)
		if len(u.targets) > targetIndex {
			u.targets[targetIndex].slider = true
		}
		track := Rect{X: b.X + 34, Y: b.Y + b.H/2 - 4, W: b.W - 88, H: 8}
		channel := channels[j]
		n := int(*channel)
		for _, e := range events {
			switch {
			case e.cancel:
				if p.drag == keyID+"/"+name {
					n = int(p.channelStart)
					p.drag = ""
					u.editEvent(keyID, editCanceled)
				}
			case e.key == keyEnter || e.key == keySpace:
				open = true
			case e.drag && track.W > 0:
				if e.press {
					p.channelStart, p.drag = *channel, keyID+"/"+name
					u.editEvent(keyID, editStarted)
				}
				if e.release {
					p.drag = ""
					u.editEvent(keyID, editCommitted)
				}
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
			if e.key == keyLeft || e.key == keyRight || e.key == keyHome || e.key == keyEnd {
				u.editEvent(keyID, editStarted|editCommitted)
			}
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
	if o.EditHex {
		u.hexField(id, keyID, value, o.HideAlpha)
	}
	return open
}
