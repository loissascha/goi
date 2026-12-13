// Package goi draws immediate-mode controls in a native desktop window.
package goi

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Zyko0/go-sdl3/sdl"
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

// UI is valid only during the frame callback.
type UI struct {
	Theme          Theme
	Width, Height  float32
	r              *sdl.Renderer
	input          *input
	font           *textCache
	x, y, w, scale float32
	targets        []target
	seen           map[string]bool
	err            error
	closed         bool
}

func (u *UI) check(err error) {
	if u.err == nil {
		u.err = err
	}
}
func (u *UI) Close() { u.closed = true }
func (u *UI) next(h float32) Rect {
	r := Rect{X: u.x, Y: u.y, W: u.w, H: h}
	u.y += h + u.Theme.Gap
	return r
}

// Row arranges child columns side by side with equal widths. Rows may nest.
func (u *UI) Row(columns ...func()) {
	if len(columns) == 0 {
		return
	}
	x, y, w := u.x, u.y, u.w
	gap := u.Theme.Gap
	cw := max(0, (w-gap*float32(len(columns)-1))/float32(len(columns)))
	bottom := y
	for j, column := range columns {
		u.x, u.y, u.w = x+float32(j)*(cw+gap), y, cw
		column()
		bottom = max(bottom, u.y)
	}
	u.x, u.y, u.w = x, bottom, w
}

func (u *UI) fill(b Rect, c Color) {
	if b.W <= 0 || b.H <= 0 || b.Y+b.H <= 0 || b.Y >= u.Height {
		return
	}
	u.check(u.r.SetDrawColor(c.R, c.G, c.B, c.A))
	u.check(u.r.RenderFillRect(&b))
}

// Each corner is a quarter-circle sampled at five points. Reuse its unit
// vectors and the fan topology across widgets, sizes and frames.
var cornerVectors, fanIndices = func() ([20]sdl.FPoint, [60]int32) {
	var vectors [20]sdl.FPoint
	var indices [60]int32
	for i := range vectors {
		angle := math.Pi * (1 + float64(i/5)/2 + float64(i%5)/8)
		s, c := math.Sincos(angle)
		vectors[i] = sdl.FPoint{X: float32(c), Y: float32(s)}
		indices[i*3+1] = int32(i + 1)
		indices[i*3+2] = int32((i+1)%len(vectors) + 1)
	}
	return vectors, indices
}()

func (u *UI) rounded(b Rect, radius float32, c Color) {
	if b.W <= 0 || b.H <= 0 || b.Y+b.H <= 0 || b.Y >= u.Height {
		return
	}
	radius = min(radius, b.W/2, b.H/2)
	if radius <= 0 {
		u.fill(b, c)
		return
	}
	tint := sdl.FColor{R: float32(c.R) / 255, G: float32(c.G) / 255, B: float32(c.B) / 255, A: float32(c.A) / 255}
	corners := [4]sdl.FPoint{
		{X: b.X + radius, Y: b.Y + radius}, {X: b.X + b.W - radius, Y: b.Y + radius},
		{X: b.X + b.W - radius, Y: b.Y + b.H - radius}, {X: b.X + radius, Y: b.Y + b.H - radius},
	}
	var vertices [21]sdl.Vertex
	vertices[0] = sdl.Vertex{Position: sdl.FPoint{X: b.X + b.W/2, Y: b.Y + b.H/2}, Color: tint}
	for i, v := range cornerVectors {
		center := corners[i/5]
		vertices[i+1] = sdl.Vertex{Position: sdl.FPoint{X: center.X + radius*v.X, Y: center.Y + radius*v.Y}, Color: tint}
	}
	u.check(u.r.RenderGeometry(nil, vertices[:], fanIndices[:]))
}

func (u *UI) label(b Rect, s string, c Color, offset float32) {
	if b.Y+b.H <= 0 || b.Y >= u.Height || b.W <= 0 {
		return
	}
	u.check(u.font.draw(u.r, b, s, c, u.scale, offset))
}

func (u *UI) Label(text string) {
	u.label(u.next(u.Theme.Height), text, u.Theme.Text, 0)
}

func (u *UI) control(id string, b Rect, edit bool) []action {
	if id == "" || u.seen[id] {
		u.check(fmt.Errorf("goi: empty or duplicate widget ID %q", id))
		return nil
	}
	u.seen[id] = true
	u.targets = append(u.targets, target{id, b, edit})
	c := u.Theme.Surface
	if contains(b, u.input.x, u.input.y) || u.input.capture == id {
		c = u.Theme.Hover
	}
	u.rounded(b, u.Theme.Radius, c)
	if u.input.focus == id {
		u.fill(Rect{X: b.X + 2, Y: b.Y + b.H/4, W: 2, H: b.H / 2}, u.Theme.Accent)
	}
	return u.input.actions[id]
}

func inset(b Rect, n float32) Rect { b.X += n; b.W -= 2 * n; return b }
func activated(events []action) bool {
	for _, e := range events {
		if e.click || e.key == sdl.K_RETURN || e.key == sdl.K_SPACE {
			return true
		}
	}
	return false
}

func (u *UI) Button(id, label string) bool {
	b := u.next(u.Theme.Height)
	events := u.control(id, b, false)
	u.label(inset(b, 12), label, u.Theme.Text, 0)
	return activated(events)
}

func (u *UI) choice(id, label string, selected *bool, radio bool) bool {
	b := u.next(u.Theme.Height)
	hit := activated(u.control(id, b, false))
	if hit {
		*selected = radio || !*selected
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
	b := u.next(u.Theme.Height)
	submit := false
	events := u.control(id, b, true)
	cursor := len(*value)
	if u.input.editor == id {
		cursor = min(cursor, u.input.cursor)
		for cursor > 0 && cursor < len(*value) && !utf8.RuneStart((*value)[cursor]) {
			cursor--
		}
	}
	for _, e := range events {
		if e.key == sdl.K_V && e.mod&(sdl.KMOD_CTRL|sdl.KMOD_GUI) != 0 {
			var err error
			e.text, err = sdl.GetClipboardText()
			u.check(err)
		}
		_, previous := utf8.DecodeLastRuneInString((*value)[:cursor])
		_, next := utf8.DecodeRuneInString((*value)[cursor:])
		switch e.key {
		case sdl.K_BACKSPACE:
			*value = (*value)[:cursor-previous] + (*value)[cursor:]
			cursor -= previous
		case sdl.K_DELETE:
			*value = (*value)[:cursor] + (*value)[cursor+next:]
		case sdl.K_LEFT:
			cursor -= previous
		case sdl.K_RIGHT:
			cursor += next
		case sdl.K_HOME:
			cursor = 0
		case sdl.K_END:
			cursor = len(*value)
		case sdl.K_RETURN:
			submit = true
		default:
			insert := strings.Map(func(r rune) rune {
				if r < ' ' {
					return -1
				}
				return r
			}, e.text)
			if insert != "" {
				*value = (*value)[:cursor] + insert + (*value)[cursor:]
				cursor += len(insert)
			}
		}
	}
	s, c := *value, u.Theme.Text
	if s == "" {
		s, c = placeholder, u.Theme.Muted
	}
	b = inset(b, 12)
	var offset float32
	if u.input.focus == id {
		u.input.editor, u.input.cursor = id, cursor
		caret := u.font.width((*value)[:cursor], u.scale)
		offset = max(0, caret-b.W+2)
		if b.W >= 2 {
			u.fill(Rect{X: b.X + caret - offset, Y: b.Y + 6, W: 1, H: b.H - 12}, u.Theme.Accent)
		}
	}
	u.label(b, s, c, offset)
	return submit
}

func (u *UI) Slider(id string, value *float32, low, high float32) bool {
	b := u.next(u.Theme.Height)
	events := u.control(id, b, false)
	if high <= low {
		return false
	}
	track := inset(b, 10)
	before := *value
	for _, e := range events {
		switch {
		case e.drag && track.W > 0:
			*value = low + (high-low)*(e.x-track.X)/track.W
		case e.key == sdl.K_LEFT:
			*value -= (high - low) / 100
		case e.key == sdl.K_RIGHT:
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
func (u *UI) InteractiveCanvas(id string, height float32, draw func(*sdl.Renderer, Rect, Pointer) error) {
	b := Rect{X: u.x, Y: u.y, W: u.w, H: height}
	events := u.control(id, b, false)
	p := Pointer{u.input.x - b.X, u.input.y - b.Y, contains(b, u.input.x, u.input.y), u.input.capture == id, activated(events)}
	u.Canvas(height, func(r *sdl.Renderer, b Rect) error { return draw(r, b, p) })
}

// Canvas reserves space and clips SDL draws to it. Coordinates are window-relative.
// The renderer and its native handles are borrowed. Restore changed render state.
func (u *UI) Canvas(height float32, draw func(*sdl.Renderer, Rect) error) {
	b := u.next(height)
	if b.W <= 0 || b.H <= 0 || b.Y+b.H <= 0 || b.Y >= u.Height {
		return
	}
	u.check(u.r.SetClipRect(&sdl.Rect{X: int32(b.X), Y: int32(b.Y), W: int32(b.W), H: int32(b.H)}))
	u.check(draw(u.r, b))
	u.check(u.r.SetClipRect(nil))
}
