package goi

import (
	"fmt"
	"math"
)

type pickerColor struct {
	last    Color
	h, s, v float32
}

type pickerState struct {
	pickerColor
	dragStart    pickerColor
	drag         string
	channelStart byte
	format       int
}

func (u *UI) pickerState(key string, c Color, f ColorFormat) *pickerState {
	i := u.input
	if i.pickers == nil {
		i.pickers = make(map[string]*pickerState)
	}
	p := i.pickers[key]
	if p == nil {
		p = &pickerState{format: int(min(f, ColorHSL))}
		i.pickers[key] = p
	}
	p.sync(c)
	return p
}

func (p *pickerState) sync(c Color) {
	if p.last.R != c.R || p.last.G != c.G || p.last.B != c.B {
		h, s, v := RGBToHSV(c)
		if s > 0 {
			p.h = h
		}
		if v > 0 {
			p.s = s
		}
		p.v = v
	}
	p.last = c
}
func (p *pickerState) applyHSV() {
	c := HSV(p.h, p.s, p.v)
	c.A = p.last.A
	p.last = c
}

func (u *UI) pickerEdit(owner string, flags uint8) {
	if !u.inColorPanel {
		u.editEvent(owner, flags)
	}
}

func (u *UI) checker(b Rect) {
	const tile = 8
	u.fill(b, Color{R: 224, G: 224, B: 224, A: 255})
	for y := float32(0); y < b.H; y += tile {
		for x := float32(int(y/tile) % 2 * tile); x < b.W; x += 2 * tile {
			u.fill(Rect{X: b.X + x, Y: b.Y + y, W: min(tile, b.W-x), H: min(tile, b.H-y)}, Color{R: 154, G: 154, B: 154, A: 255})
		}
	}
}

func (u *UI) paintSwatch(key string, b Rect, c Color) {
	if c.A != 255 {
		u.checker(b)
	}
	u.fill(b, c)
	if key != "" && (u.input.focus == key || contains(u.visible(b), u.input.x, u.input.y)) {
		u.border(b, 0, 2, u.Theme.Accent)
	} else {
		u.border(b, 0, 1, u.Theme.Muted)
	}
}

// ColorSwatch draws a clickable color sample over a transparency grid.
func (u *UI) ColorSwatch(id string, c Color) bool {
	return u.swatch(u.widgetID(id), u.next(u.Theme.Height), c)
}
func (u *UI) swatch(key string, b Rect, c Color) bool {
	if _, ok := u.registerControl(key, b, false); !ok {
		return false
	}
	u.paintSwatch(key, b, c)
	return !u.disabled && activated(u.input.actions[key])
}

func pickerHex(c Color, hide bool) string {
	s := hexRGBA(c)
	if hide {
		return s[:7]
	}
	return s
}

type colorDraft struct {
	text          string
	initial, last Color
}

func (u *UI) hexField(id, owner string, c *Color, hide bool) {
	key := u.widgetID(id + "/hex")
	i := u.input
	draft := pickerHex(*c, hide)
	d, active := i.hexDrafts[key]
	if active && d.last != *c {
		delete(i.hexDrafts, key)
		active = false
	}
	if active {
		draft = d.text
	}
	before := draft
	index := len(u.targets)
	submit := u.TextField(id+"/hex", "Hex color", &draft)
	if u.disabled {
		return
	}
	if len(u.targets) > index {
		u.targets[index].numeric = true
	}
	if !active {
		if before == draft {
			return
		}
		d.initial = *c
		u.pickerEdit(owner, editStarted)
	}
	v, explicit, err := parseHex(draft)
	cancel := false
	for _, e := range i.actions[key] {
		cancel = cancel || e.cancel
	}
	if err == nil {
		// Four digits can be an intermediate step toward six. Preserve
		// alpha from the start of the edit for all RGB-only replacements.
		if hide || !explicit {
			v.A = d.initial.A
		}
		*c = v
	}
	if !cancel && i.focus == key && !submit {
		if i.hexDrafts == nil {
			i.hexDrafts = make(map[string]colorDraft)
		}
		d.text, d.last = draft, *c
		i.hexDrafts[key] = d
		return
	}
	delete(i.hexDrafts, key)
	if cancel || err != nil {
		*c = d.initial
		delete(i.histories, key)
		u.pickerEdit(owner, editCanceled)
	} else {
		u.pickerEdit(owner, editCommitted)
	}
}

func (u *UI) colorEditor(id string, p *pickerState, o ColorPickerOptions) {
	owner := u.widgetID(id)
	base := id + "/editor"
	key := u.widgetID(base)
	side := max(0, min(positive(o.PickerSize, 200), u.w-32))
	b := u.next(side)
	b.X += (b.W - side - 32) / 2
	b.W = side
	plane, strip := planeWheel, stripValue
	if o.Shape == ColorSquare {
		plane, strip = planeSquare, stripHue
	}
	u.pickerTrack(owner, key+"/plane", b, p, plane)
	b.X += side + 10
	b.W = 22
	u.pickerTrack(owner, key+"/strip", b, p, strip)
	if !o.HideAlpha {
		parts := u.Split(Flex(1), Fixed(74))
		track := parts[0].next(u.Theme.Height)
		track.Y += track.H / 4
		track.H /= 2
		parts[0].pickerTrack(owner, key+"/alpha", track, p, stripAlpha)
		a := int(p.last.A)
		if parts[1].colorNumber(base+"/A", owner, "A", &a, 255) {
			p.last.A = byte(a)
		}
	}
	var current Rect
	if u.inColorPanel {
		cols := u.Columns(2)
		original := u.input.colorPanel.original
		if cols[0].ColorSwatch(base+"/original", original.last) {
			p.pickerColor = original
		}
		current = cols[1].next(u.Theme.Height)
	} else {
		current = u.next(u.Theme.Height)
	}
	previous := p.format
	formats := []string{"HEX", "RGB", "HSV", "HSL"}
	u.Tabs(base+"/format", formats, &p.format)
	if previous != p.format {
		if d, ok := u.input.hexDrafts[key+"/hex"]; ok && d.last == p.last {
			if _, err := ParseHex(d.text); err != nil {
				p.sync(d.initial)
				u.pickerEdit(owner, editCanceled)
			} else {
				u.pickerEdit(owner, editCommitted)
			}
		}
		name := formats[previous]
		for j := range 3 {
			if _, ok := u.input.numbers[key+"/"+name+"/"+name[j:j+1]]; ok {
				u.pickerEdit(owner, editCommitted)
			}
		}
	}
	if ColorFormat(p.format) == ColorHEX {
		c := p.last
		u.hexField(base, owner, &c, o.HideAlpha)
		p.sync(c)
	} else {
		u.colorNumbers(base, owner, p)
	}
	n := max(1, int((u.w+4)/34))
	for j, c := range o.Palette {
		if j%n == 0 {
			b = u.next(28)
			b.W = (b.W+4)/float32(n) - 4
		}
		if u.swatch(fmt.Sprintf("%s/palette/%d", key, j), b, c) {
			if o.HideAlpha {
				c.A = p.last.A
			}
			p.sync(c)
			u.pickerEdit(owner, editStarted|editCommitted)
		}
		b.X += b.W + 4
	}
	u.paintSwatch("", current, p.last)
}

func (u *UI) colorNumber(id, owner, label string, n *int, limit int) bool {
	changed := u.NumberField(id, n, 0, limit, NumberFieldOptions{Prefix: label, HideButtons: true, Style: TextFieldStyle{Padding: 5}})
	if flags := u.edits[u.widgetID(id)]; flags != 0 {
		u.pickerEdit(owner, flags)
	}
	return changed
}

func (u *UI) colorNumbers(base, owner string, p *pickerState) {
	cols := u.Columns(3)
	f := ColorFormat(p.format)
	h, s, v := p.h, p.s, p.v
	names := "HSV"
	if f == ColorHSL {
		names = "HSL"
		_, s, v = RGBToHSL(p.last)
	}
	if f == ColorRGB {
		names = "RGB"
	}
	for j := range 3 {
		label := names[j : j+1]
		id := base + "/" + names + "/" + label
		if f == ColorRGB {
			c := p.last
			channel := [3]*byte{&c.R, &c.G, &c.B}[j]
			n := int(*channel)
			if cols[j].colorNumber(id, owner, label, &n, 255) {
				*channel = byte(n)
				p.sync(c)
			}
			continue
		}
		component := [3]*float32{&h, &s, &v}[j]
		limit, scale := 100, float32(100)
		if j == 0 {
			limit, scale = 360, 1
		}
		n := int(math.Round(float64(*component * scale)))
		if cols[j].colorNumber(id, owner, label, &n, limit) {
			*component = float32(n) / scale
			p.h = h
			if f == ColorHSV {
				p.s, p.v = s, v
				p.applyHSV()
			} else {
				c := HSL(h, s, v)
				c.A = p.last.A
				p.sync(c)
			}
		}
	}
	u.finishColumns()
}
