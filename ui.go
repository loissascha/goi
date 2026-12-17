// Package goi draws immediate-mode controls in a native desktop window.
package goi

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
)

type Color = color.NRGBA

// Theme dimensions use logical units and scale with the display.
type Theme struct {
	Background, Surface, Hover, Accent, Text, Muted Color
	Padding, Gap, Height, FontSize                  float32
	Radius                                          float32 // corner radius of control surfaces; zero for square corners
}

func Dark() Theme {
	return Theme{
		Background: Color{R: 22, G: 25, B: 32, A: 255},
		Surface:    Color{R: 42, G: 48, B: 60, A: 255},
		Hover:      Color{R: 58, G: 68, B: 84, A: 255},
		Accent:     Color{R: 105, G: 203, B: 183, A: 255},
		Text:       Color{R: 243, G: 246, B: 251, A: 255},
		Muted:      Color{R: 170, G: 182, B: 199, A: 255},
		Padding:    20, Gap: 8, Height: 38, FontSize: 16,
		Radius: 7,
	}
}

func Light() Theme {
	t := Dark()
	t.Background = Color{R: 245, G: 247, B: 250, A: 255}
	t.Surface = Color{R: 228, G: 233, B: 241, A: 255}
	t.Hover = Color{R: 213, G: 222, B: 234, A: 255}
	t.Text = Color{R: 25, G: 34, B: 48, A: 255}
	t.Muted = Color{R: 82, G: 97, B: 118, A: 255}
	t.Accent = Color{R: 19, G: 117, B: 101, A: 255}
	return t
}

// UI is a vertical stack of widgets, valid only during the frame callback.
// Width is the window width on the root and the allocated width in a column.
// Height is the viewport height. Columns inherit a copy of the parent's Theme.
type UI struct {
	Theme         Theme
	Width, Height float32
	x, y, w       float32
	children      []UI
	view          *viewport
	finished      bool
	*frameState
}

// All regions contribute to one ordered list of targets and one ID namespace.
type frameState struct {
	pending        []func()
	drawing        *UI
	menuItems      []MenuItem
	views          []*viewport
	tipID, tipText string
	window         *windowState
	r              *Renderer
	input          *input
	font           *textCache
	scale          float32
	targets        []target
	seen           map[string]bool
	err            error
	closed         bool
	ended          bool
}

func (u *UI) check(err error) {
	if u.err == nil {
		u.err = err
	}
}
func (u *UI) Close() {
	if u.valid() {
		u.closed = true
	}
}
func (u *UI) next(h float32) Rect {
	if !u.valid() {
		return Rect{}
	}
	u.finishColumns()
	r := Rect{X: u.x, Y: u.y, W: u.w, H: h}
	u.y += h + u.Theme.Gap
	return r
}

func (u *UI) fill(b Rect, c Color) {
	if u.pending != nil {
		u.pending = append(u.pending, func() { u.fill(b, c) })
		return
	}
	b = u.visible(b)
	if b.W <= 0 || b.H <= 0 || b.Y+b.H <= 0 || b.Y >= u.Height {
		return
	}
	u.check(u.r.SetDrawColor(c.R, c.G, c.B, c.A))
	u.check(u.r.RenderFillRect(&b))
}

// Each corner is a quarter-circle sampled at five points. Reuse its unit
// vectors and the fan topology across widgets, sizes and frames.
var cornerVectors, fanIndices = func() ([20]Point, [60]int32) {
	var vectors [20]Point
	var indices [60]int32
	for i := range vectors {
		angle := math.Pi * (1 + float64(i/5)/2 + float64(i%5)/8)
		s, c := math.Sincos(angle)
		vectors[i] = Point{X: float32(c), Y: float32(s)}
		indices[i*3+1] = int32(i + 1)
		indices[i*3+2] = int32((i+1)%len(vectors) + 1)
	}
	return vectors, indices
}()

func (u *UI) rounded(b Rect, radius float32, c Color) {
	if u.pending != nil {
		u.pending = append(u.pending, func() { u.rounded(b, radius, c) })
		return
	}
	visible := u.visible(b)
	if visible.W <= 0 || visible.H <= 0 || b.Y+b.H <= 0 || b.Y >= u.Height {
		return
	}
	radius = min(radius, b.W/2, b.H/2)
	if radius <= 0 {
		u.fill(b, c)
		return
	}
	if visible != b {
		u.check(u.r.SetClipRect(renderClip(visible)))
		defer u.r.SetClipRect(nil)
	}
	u.check(u.drawPaint(Solid(c), b, radius))
}

func roundedPoints(b Rect, radius float32) [21]Point {
	corners := [4]Point{
		{X: b.X + radius, Y: b.Y + radius}, {X: b.X + b.W - radius, Y: b.Y + radius},
		{X: b.X + b.W - radius, Y: b.Y + b.H - radius}, {X: b.X + radius, Y: b.Y + b.H - radius},
	}
	var points [21]Point
	points[0] = Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	for i, v := range cornerVectors {
		center := corners[i/5]
		points[i+1] = Point{X: center.X + radius*v.X, Y: center.Y + radius*v.Y}
	}
	return points
}

func (u *UI) label(b Rect, s string, c Color, offset float32) {
	if u.pending != nil {
		u.pending = append(u.pending, func() { u.label(b, s, c, offset) })
		return
	}
	visible := u.visible(b)
	if b.Y+b.H <= 0 || b.Y >= u.Height || visible.W <= 0 || visible.H <= 0 {
		return
	}
	u.check(u.font.draw(u.r, b, visible, s, c, u.scale, offset))
}

// TextAlign positions text horizontally within its bounds.
type TextAlign uint8

const (
	AlignDefault TextAlign = iota
	AlignLeft
	AlignCenter
	AlignRight
)

func (u *UI) alignedLabel(b Rect, text string, c Color, align TextAlign) {
	if b.W <= 0 || text == "" {
		return
	}
	var offset float32
	if align == AlignRight || align == AlignCenter {
		offset = u.font.width(text, u.scale) - b.W
		if align == AlignCenter {
			offset /= 2
		}
	}
	u.label(b, text, c, offset)
}

func (u *UI) Label(text string) {
	u.label(u.next(u.Theme.Height), text, u.Theme.Text, 0)
}

func (u *UI) reserve(id string) bool {
	if u.finished {
		return false
	}
	if id == "" || u.seen[id] {
		u.check(fmt.Errorf("goi: empty or duplicate widget ID %q", id))
		return false
	}
	u.seen[id] = true
	return true
}

func (u *UI) registerControl(id string, b Rect, edit bool) (Rect, bool) {
	if !u.reserve(id) {
		return Rect{}, false
	}
	box := u.visible(b)
	u.targets = append(u.targets, target{id: id, box: box, edit: edit, full: b, parent: u.view})
	return box, true
}

func (u *UI) control(id string, b Rect, edit bool) []action {
	return u.controlWithHover(id, b, edit, u.Theme.Hover)
}

func (u *UI) controlWithHover(id string, b Rect, edit bool, hover Color) []action {
	box, ok := u.registerControl(id, b, edit)
	if !ok {
		return nil
	}
	c := u.Theme.Surface
	if contains(box, u.input.x, u.input.y) || u.input.capture == id {
		c = hover
	}
	u.rounded(b, u.Theme.Radius, c)
	u.focusMark(id, b)
	return u.input.actions[id]
}

func (u *UI) focusMark(id string, b Rect) {
	if u.input.focus == id {
		u.fill(Rect{X: b.X + 2, Y: b.Y + b.H/4, W: 2, H: b.H / 2}, u.Theme.Accent)
	}
}

func inset(b Rect, n float32) Rect { b.X += n; b.W -= 2 * n; return b }
func activated(events []action) bool {
	for _, e := range events {
		if e.click || e.key == keyEnter || e.key == keySpace {
			return true
		}
	}
	return false
}

func (u *UI) Button(id, label string) bool {
	return u.IconButton(id, nil, label)
}

func (u *UI) choice(id, label string, selected *bool, radio bool) bool {
	b := u.next(u.Theme.Height)
	hit := activated(u.control(id, b, false))
	if hit {
		*selected = radio || !*selected
	}
	if b.W < 26 {
		return hit
	}
	box := Rect{X: b.X + 10, Y: b.Y + b.H/2 - 8, W: 16, H: 16}
	radius := float32(3)
	if radio {
		radius = 8
	}
	u.rounded(box, radius, u.Theme.Muted)
	box.X += 2
	box.Y += 2
	box.W -= 4
	box.H -= 4
	if *selected {
		u.rounded(box, radius, u.Theme.Accent)
	} else {
		u.rounded(box, radius, u.Theme.Surface)
	}
	b.X += 36
	b.W -= 40
	u.label(b, label, u.Theme.Text, 0)
	return hit
}

func (u *UI) Checkbox(id, label string, value *bool) bool {
	return u.choice(id, label, value, false)
}

// Radio returns true on activation. Store the selected option in application state.
func (u *UI) Radio(id, label string, selected bool) bool {
	return u.choice(id, label, &selected, true)
}

// TextField edits a single line. Enter returns true for submission.
func (u *UI) TextField(id, placeholder string, value *string) bool {
	return u.textField(id, placeholder, value, false)
}

func (u *UI) textField(id, placeholder string, value *string, number bool) bool {
	b := u.next(u.Theme.Height)
	submit := false
	events := u.control(id, b, true)
	if u.finished {
		return false
	}
	b = inset(b, 12)
	sel := selection{cursor: len(*value), anchor: len(*value)}
	if u.input.editor == id {
		sel = u.input.selection
		sel.clamp(*value)
	}
	for _, e := range events {
		if e.drag {
			sel.cursor = u.font.indexAt(*value, e.x-b.X+sel.offset, u.scale)
			if e.press {
				sel.anchor = sel.cursor
			}
		} else if e.key == keyEnter {
			submit = true
		} else {
			old, prev := *value, sel
			sel.apply(value, e, u.input.copyText)
			if number && *value != "" && *value != "-" {
				if _, err := strconv.Atoi(*value); err != nil {
					*value, sel = old, prev
				}
			}
		}
	}
	s, c := *value, u.Theme.Text
	if s == "" {
		s, c = placeholder, u.Theme.Muted
	}
	var offset float32
	if u.input.focus == id {
		caret := u.font.width((*value)[:sel.cursor], u.scale)
		// Keep the visible range stable while selecting backwards in a long field.
		offset = max(0, min(caret, sel.offset), caret-b.W+2)
		if offset > 0 {
			offset = min(offset, max(0, u.font.width(*value, u.scale)-b.W+2))
		}
		sel.offset = offset
		u.input.editor, u.input.selection = id, sel
		if b.W >= 2 {
			if sel.cursor != sel.anchor {
				other := u.font.width((*value)[:sel.anchor], u.scale)
				left, right := max(0, min(caret, other)-offset), min(b.W, max(caret, other)-offset)
				highlight := u.Theme.Accent
				highlight.A = 100
				u.fill(Rect{X: b.X + left, Y: b.Y + 5, W: right - left, H: b.H - 10}, highlight)
			}
			u.fill(Rect{X: b.X + caret - offset, Y: b.Y + 6, W: 1, H: b.H - 12}, u.Theme.Accent)
		}
	}
	u.label(b, s, c, offset)
	return submit
}

func (u *UI) Slider(id string, value *float32, low, high float32) bool {
	b := u.next(u.Theme.Height)
	n := len(u.targets)
	events := u.control(id, b, false)
	if len(u.targets) > n {
		u.targets[n].slider = true
	}
	if high <= low || b.W < 20 {
		return false
	}
	track := inset(b, 10)
	before := *value
	for _, e := range events {
		switch {
		case e.drag && track.W > 0:
			*value = low + (high-low)*(e.x-track.X)/track.W
		case e.key == keyLeft:
			*value -= (high - low) / 100
		case e.key == keyRight:
			*value += (high - low) / 100
		}
	}
	*value = min(high, max(low, *value))
	track.Y += track.H/2 - 2
	track.H = 4
	u.fill(track, u.Theme.Muted)
	track.W *= (*value - low) / (high - low)
	u.fill(track, u.Theme.Accent)
	u.fill(Rect{X: track.X + track.W - 4, Y: track.Y - 5, W: 8, H: 14}, u.Theme.Text)
	return *value != before
}

func (u *UI) Progress(fraction float32) {
	b := u.next(6)
	u.fill(b, u.Theme.Surface)
	b.W *= min(1, max(0, fraction))
	u.fill(b, u.Theme.Accent)
}

func (u *UI) Separator() { u.fill(u.next(1), u.Theme.Surface) }

// Disclosure toggles an inline section; declare its contents when it returns true.
func (u *UI) Disclosure(id, label string, open *bool) bool {
	marker := "+   "
	if *open {
		marker = "−   "
	}
	if u.Button(id, marker+label) {
		*open = !*open
	}
	return *open
}

// Select shows an expandable list of choices. It returns true on selection.
// IDs under id+"/option/" are reserved for the list items.
func (u *UI) Select(id, placeholder string, labels []string, selected *int, open *bool) bool {
	label := placeholder
	if *selected >= 0 && *selected < len(labels) {
		label = labels[*selected]
	}
	if !u.Disclosure(id, label, open) {
		return false
	}
	for j, s := range labels {
		if u.Radio(id+"/option/"+strconv.Itoa(j), s, *selected == j) {
			*selected = j
			*open = false
			u.input.focus = id
			return true
		}
	}
	return false
}

// Pointer describes the primary pointer for a custom control. X and Y are
// relative to its top-left corner, including while dragging outside the rect.
type Pointer struct {
	X, Y                   float32
	Hovered, Held, Clicked bool
}

// InteractiveCanvas adds hit testing, capture and keyboard activation to Canvas.
func (u *UI) InteractiveCanvas(id string, height float32, draw func(*Renderer, Rect, Pointer) error) {
	b := u.next(height)
	events := u.control(id, b, false)
	p := Pointer{u.input.x - b.X, u.input.y - b.Y, contains(u.visible(b), u.input.x, u.input.y), u.input.capture == id, activated(events)}
	u.canvas(b, func(r *Renderer, b Rect) error { return draw(r, b, p) })
}

// Canvas reserves space and clips renderer draws to it. Coordinates are window-relative.
// The renderer and its native handles are borrowed. Restore changed render state.
func (u *UI) Canvas(height float32, draw func(*Renderer, Rect) error) {
	u.canvas(u.next(height), draw)
}

func (u *UI) canvas(b Rect, draw func(*Renderer, Rect) error) {
	if u.pending != nil {
		u.pending = append(u.pending, func() { u.canvas(b, draw) })
		return
	}
	visible := u.visible(b)
	if visible.W <= 0 || visible.H <= 0 || b.Y+b.H <= 0 || b.Y >= u.Height {
		return
	}
	u.check(u.r.SetClipRect(renderClip(visible)))
	prev := u.drawing
	u.drawing = u
	u.check(draw(u.r, b))
	u.drawing = prev
	u.check(u.r.SetClipRect(nil))
}

// Panel painting may run after the region's layout handle has expired.
// Only drawing operations are available during that callback.
func (u *UI) canDraw() bool {
	return u.drawing == u || u.valid()
}
