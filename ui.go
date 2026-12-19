// Package goi draws immediate-mode controls in a native desktop window.
package goi

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"unicode/utf8"
)

type Color = color.NRGBA

// Theme dimensions use logical units and scale with the display.
type Theme struct {
	Styles                                          *WidgetStyles
	Background, Surface, Hover, Accent, Text, Muted Color
	Danger, OnAccent                                Color // OnAccent defaults to contrasting black or white.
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
		Danger:     Color{R: 247, G: 111, B: 116, A: 255},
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
	t.Danger = Color{R: 184, G: 36, B: 52, A: 255}
	return t
}

// UI is a vertical stack of widgets, valid only during the frame callback.
// Width is the window width on the root and the allocated width in a column.
// Height is the viewport height. Columns inherit a copy of the parent's Theme.
type UI struct {
	Theme         Theme
	Width, Height float32
	x, y, w       float32
	bottom        float32
	scope         string
	vertical      bool
	children      []UI
	view          *viewport
	finished      bool
	disabled      bool
	input         *input
	*frameState
}

// All regions contribute to one ordered list of targets and one ID namespace.
type frameState struct {
	drawColorPanel      func()
	inColorPanel        bool
	edits               map[string]uint8
	modalOpen           *bool
	modalIDs            map[string]bool
	windowWidth         float32
	focusRequest        string
	inModal             bool
	inactive            []target
	changed             map[string]bool
	canvasClip          Rect
	modal               func(*UI)
	pending             []func()
	drawing             *UI
	menuItems           []MenuItem
	views               []*viewport
	tipID, tipText      string
	tipTheme, menuTheme Theme
	tipOptions          TooltipOptions
	menuStyle           MenuStyle
	window              *windowState
	r                   *Renderer
	font                *textCache
	scale               float32
	targets             []target
	seen                map[string]bool
	err                 error
	closed, confirmed   bool
	ended               bool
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
	if s == "" || b.W <= 0 || b.H <= 0 {
		return
	}
	face := u.typeface()
	if u.pending != nil {
		u.pending = append(u.pending, func() { u.drawLabel(face, b, s, c, offset) })
		return
	}
	u.drawLabel(face, b, s, c, offset)
}

func (u *UI) drawLabel(face *textCache, b Rect, s string, c Color, offset float32) {
	visible := u.visible(b)
	if b.Y+b.H <= 0 || b.Y >= u.Height || visible.W <= 0 || visible.H <= 0 {
		return
	}
	u.check(face.draw(u.r, b, visible, s, c, u.scale, offset))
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
		offset = u.typeface().width(text, u.scale) - b.W
		if align == AlignCenter {
			offset /= 2
		}
	}
	u.label(b, text, c, offset)
}

func (u *UI) Label(text string, style ...LabelStyle) {
	u.IconLabel(nil, text, style...)
}

func (u *UI) reserve(id string) bool {
	if u.finished {
		return false
	}
	if id == "" {
		u.check(fmt.Errorf("goi: empty widget ID"))
		return false
	}
	if _, exists := u.seen[id]; exists {
		first, where := "page", "page"
		if u.inModal {
			where = fmt.Sprintf("modal %q", u.input.modalID)
			if u.modalIDs[id] {
				first = where
			}
		}
		u.check(fmt.Errorf("goi: duplicate widget ID %q (first: %s, again: %s); use UI.Scope with distinct keys when reusing controls", id, first, where))
		return false
	}
	u.seen[id] = !u.disabled
	if u.inModal {
		if u.modalIDs == nil {
			u.modalIDs = make(map[string]bool)
		}
		u.modalIDs[id] = true
	}
	return true
}

func (u *UI) registerControl(id string, b Rect, edit bool) (Rect, bool) {
	if !u.reserve(id) {
		return Rect{}, false
	}
	box := u.visible(b)
	t := target{id: id, box: box, edit: edit, full: b, parent: u.view}
	if u.disabled {
		u.inactive = append(u.inactive, t)
		return box, true
	}
	u.targets = append(u.targets, t)
	if u.focusRequest == id && u.canFocus() {
		u.setFocus(id)
	}
	return box, true
}

func (u *UI) control(id string, b Rect, edit bool) []action {
	events, _, _ := u.surface(id, b, edit, SurfaceStyle{})
	return events
}

func (u *UI) controlWithHover(id string, b Rect, edit bool, hover Color) []action {
	events, _, _ := u.surface(id, b, edit, SurfaceStyle{HoverBackground: Solid(hover)})
	return events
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

func (u *UI) Button(id, label string, style ...ButtonStyle) bool {
	return u.IconButton(id, nil, label, style...)
}

// ChoiceStyle configures the shared checkbox and radio indicator.
type ChoiceStyle struct {
	Background, HoverBackground                               Paint
	Text, IndicatorColor, SelectedColor, BorderColor          Color
	IndicatorSize, IndicatorRadius, BorderWidth, Gap, Padding float32
	CheckIcon                                                 *Icon
}

func (u *UI) choice(id, label string, selected *bool, radio bool, style []ChoiceStyle) bool {
	id = u.widgetID(id)
	s := styled(u.styles().Choice, style)
	b := u.next(u.Theme.Height)
	events, _, _ := u.surface(id, b, false, SurfaceStyle{Background: s.Background, HoverBackground: s.HoverBackground})
	hit := activated(events)
	if hit {
		u.markChanged(id, !radio || !*selected)
		*selected = radio || !*selected
	}
	pad := dimension(s.Padding, 10)
	size := min(b.H, positive(s.IndicatorSize, 16))
	if b.W < pad+size {
		return hit
	}
	box := Rect{X: b.X + pad, Y: b.Y + (b.H-size)/2, W: size, H: size}
	radius := float32(3)
	if radio {
		radius = size / 2
	}
	radius = dimension(s.IndicatorRadius, radius)
	border := min(size/2, dimension(s.BorderWidth, 2))
	if border > 0 {
		u.rounded(box, radius, colorOr(s.BorderColor, u.Theme.Muted))
	}
	box.X += border
	box.Y += border
	box.W -= 2 * border
	box.H -= 2 * border
	if *selected {
		u.rounded(box, radius, colorOr(s.SelectedColor, u.Theme.Accent))
		if s.CheckIcon != nil {
			u.tintIcon(s.CheckIcon, box, u.Theme.Background)
		}
	} else {
		u.rounded(box, radius, colorOr(s.IndicatorColor, u.Theme.Surface))
	}
	dx := pad + size + dimension(s.Gap, 10)
	b.X += dx
	b.W -= dx + 4
	u.label(b, label, colorOr(s.Text, u.Theme.Text), 0)
	return hit
}

func (u *UI) Checkbox(id, label string, value *bool, style ...ChoiceStyle) bool {
	return u.choice(id, label, value, false, style)
}

// Radio returns true on activation. Store the selected option in application state.
func (u *UI) Radio(id, label string, selected bool, style ...ChoiceStyle) bool {
	return u.choice(id, label, &selected, true, style)
}

// TextField edits a single line. Enter returns true for submission.
func (u *UI) TextField(id, placeholder string, value *string, options ...TextFieldOptions) bool {
	return u.textField(id, placeholder, value, false, option(options), "", "")
}

func (u *UI) textField(id, placeholder string, value *string, number bool, o TextFieldOptions, prefix, suffix string) bool {
	id = u.widgetID(id)
	before := *value
	b := u.next(u.Theme.Height)
	submit := false
	style, events := u.field(id, b, o.Style, o.ReadOnly)
	if u.finished {
		return false
	}
	body := *u
	u = &body
	u.Theme.FontSize = positive(style.FontSize, u.Theme.FontSize)
	face := u.typeface()
	b = inset(b, style.Padding)
	affix := func(text string, icon *Icon, leading bool) Rect {
		box := b
		box.W = 0
		if icon != nil {
			box.W = min(u.Theme.FontSize, b.H)
		} else if text != "" {
			box.W = face.width(text, u.scale)
		}
		if box.W <= 0 {
			return box
		}
		box.W = min(max(0, b.W), box.W)
		if leading {
			b.X += box.W + u.Theme.Gap
		} else {
			box.X += b.W - box.W
		}
		b.W -= box.W + u.Theme.Gap
		u.iconLabel(box, icon, text, LabelStyle{Text: style.Placeholder})
		return box
	}
	affix(prefix, o.LeadingIcon, true)
	affix(suffix, o.TrailingIcon, false)
	var clear Rect
	if o.Clearable && !o.ReadOnly && *value != "" {
		clear = affix("×", nil, false)
	}
	copyText := u.input.copyText
	if o.Password {
		copyText = nil
	}
	sel := selection{cursor: len(*value), anchor: len(*value)}
	if u.input.editor == id {
		sel = u.input.selection
		sel.clamp(*value)
	}
	noHistory := o.Password || o.ReadOnly
	u.input.history(id, *value, noHistory)
	for _, e := range events {
		if u.input.restore(id, value, &sel, e, noHistory) {
			continue
		}
		snapshot := editSnapshot{*value, sel}
		if e.drag {
			if contains(clear, e.x, e.y) {
				if e.click {
					*value = ""
					sel = selection{}
					u.input.record(id, snapshot, *value, sel, e, noHistory)
				}
				continue
			}
			display := fieldText(*value, o.Password)
			pos := face.indexAt(display, e.x-b.X+sel.offset-u.fieldOffset(display, b, style.Align), u.scale)
			if o.Password {
				count := utf8.RuneCountInString(display[:pos])
				pos = 0
				for range count {
					_, n := utf8.DecodeRuneInString((*value)[pos:])
					pos += n
				}
			}
			sel.cursor = pos
			if e.press {
				sel.anchor = sel.cursor
			}
		} else if e.key == keyEnter {
			submit = !o.ReadOnly
		} else {
			old, prev := *value, sel
			sel.fieldEdit(value, e, copyText, false, o.ReadOnly, o.MaxLength)
			if number && *value != "" && *value != "-" {
				if _, err := strconv.Atoi(*value); err != nil {
					*value, sel = old, prev
				}
			}
			u.input.record(id, snapshot, *value, sel, e, noHistory)
		}
	}
	s, c := fieldText(*value, o.Password), style.Text
	if s == "" {
		s, c = placeholder, style.Placeholder
	}
	shift := u.fieldOffset(s, b, style.Align)
	b.X += shift
	b.W -= shift
	var offset float32
	if u.input.focus == id {
		caret := face.width(fieldText((*value)[:sel.cursor], o.Password), u.scale)
		// Keep the visible range stable while selecting backwards in a long field.
		margin := max(2, style.CaretWidth)
		offset = max(0, min(caret, sel.offset), caret-b.W+margin)
		if offset > 0 {
			offset = min(offset, max(0, face.width(fieldText(*value, o.Password), u.scale)-b.W+margin))
		}
		sel.offset = offset
		u.input.editor, u.input.selection = id, sel
		if b.W >= margin {
			if sel.cursor != sel.anchor {
				other := face.width(fieldText((*value)[:sel.anchor], o.Password), u.scale)
				left, right := max(0, min(caret, other)-offset), min(b.W, max(caret, other)-offset)
				u.fill(Rect{X: b.X + left, Y: b.Y + 5, W: right - left, H: b.H - 10}, style.Selection)
			}
			if !o.ReadOnly {
				u.fill(Rect{X: b.X + caret - offset, Y: b.Y + 6, W: style.CaretWidth, H: b.H - 12}, style.Caret)
			}
		}
	}
	u.label(b, s, c, offset)
	if !number {
		u.markChanged(id, before != *value)
	}
	return submit
}

type SliderStyle struct {
	Track, FilledTrack                                Paint
	Thumb                                             Color
	TrackHeight, ThumbWidth, ThumbHeight, ThumbRadius float32
}

type SliderOptions struct {
	Style                SliderStyle
	Step                 float32
	ShowValue, ShowTicks bool
	Format               func(float32) string
}

func (u *UI) Slider(id string, value *float32, low, high float32, options ...SliderOptions) bool {
	id = u.widgetID(id)
	o := option(options)
	s := styled(u.styles().Slider, []SliderStyle{o.Style})
	b := u.next(u.Theme.Height)
	n := len(u.targets)
	events := u.control(id, b, false)
	if len(u.targets) > n {
		u.targets[n].slider = true
	}
	if high <= low || b.W < 20 {
		return false
	}
	thumbW := min(b.W, positive(s.ThumbWidth, 8))
	track := inset(b, max(10, thumbW/2))
	var label Rect
	if o.ShowValue {
		label = b
		label.W = min(70, b.W/3)
		label.X += b.W - label.W
		track.W = max(0, track.W-label.W)
	}
	step := positive(o.Step, (high-low)/100)
	before := *value
	for _, e := range events {
		switch {
		case e.cancel:
			if u.input.sliderID == id {
				*value = u.input.sliderStart
				u.input.sliderID = ""
				u.editEvent(id, editCanceled)
			}
			continue
		case e.drag && track.W > 0:
			if e.press {
				u.input.sliderID, u.input.sliderStart = id, *value
				u.editEvent(id, editStarted)
			}
			if e.release {
				u.input.sliderID = ""
				u.editEvent(id, editCommitted)
			}
			*value = low + (high-low)*(e.x-track.X)/track.W
		case e.key == keyLeft:
			*value -= step
		case e.key == keyRight:
			*value += step
		case e.key == keyHome:
			*value = low
		case e.key == keyEnd:
			*value = high
		default:
			continue
		}
		if !e.drag && u.input.sliderID != id {
			u.editEvent(id, editStarted|editCommitted)
		}
		if o.Step > 0 && *value < high && e.drag {
			*value = low + float32(math.Round(float64((*value-low)/step)))*step
		}
		*value = min(high, max(low, *value))
	}
	*value = min(high, max(low, *value))
	track.H = min(b.H, positive(s.TrackHeight, 4))
	track.Y += (b.H - track.H) / 2
	u.paintBox(track, paintOr(s.Track, Solid(u.Theme.Muted)), 0)
	if o.ShowTicks && o.Step > 0 && (high-low)/step <= min(512, track.W/2) {
		for i := 1; float32(i)*step < high-low; i++ {
			u.fill(Rect{X: track.X + track.W*float32(i)*step/(high-low), Y: track.Y + track.H, W: 1, H: 3}, u.Theme.Muted)
		}
	}
	track.W *= (*value - low) / (high - low)
	u.paintBox(track, paintOr(s.FilledTrack, Solid(u.Theme.Accent)), 0)
	thumbH := min(b.H, positive(s.ThumbHeight, 14))
	u.rounded(Rect{X: track.X + track.W - thumbW/2, Y: b.Y + (b.H-thumbH)/2, W: thumbW, H: thumbH}, s.ThumbRadius, colorOr(s.Thumb, u.Theme.Text))
	if o.ShowValue {
		text := strconv.FormatFloat(float64(*value), 'f', -1, 32)
		if o.Format != nil {
			text = o.Format(*value)
		}
		u.alignedLabel(inset(label, 4), text, u.Theme.Text, AlignRight)
	}
	return u.markChanged(id, *value != before)
}

type ProgressStyle struct {
	Background, Fill Paint
	Height, Radius   float32
	Text             Color
}

func (u *UI) Progress(fraction float32, style ...ProgressStyle) {
	s := styled(u.styles().Progress, style)
	b := u.next(positive(s.Height, 6))
	u.paintBox(b, paintOr(s.Background, Solid(u.Theme.Surface)), s.Radius)
	full := b
	b.W *= min(1, max(0, fraction))
	u.paintBox(b, paintOr(s.Fill, Solid(u.Theme.Accent)), s.Radius)
	if s.Text.A != 0 {
		u.alignedLabel(full, fmt.Sprintf("%.0f%%", min(1, max(0, fraction))*100), s.Text, AlignCenter)
	}
}

type SeparatorStyle struct {
	Color            Color
	Thickness, Inset float32
}

func (u *UI) Separator(style ...SeparatorStyle) {
	s := styled(u.styles().Separator, style)
	u.fill(inset(u.next(positive(s.Thickness, 1)), max(0, s.Inset)), colorOr(s.Color, u.Theme.Surface))
}

type DisclosureOptions struct {
	Style                       ButtonStyle
	ExpandedIcon, CollapsedIcon *Icon
}

// Disclosure toggles an inline section; declare its contents when it returns true.
func (u *UI) Disclosure(id, label string, open *bool, options ...DisclosureOptions) bool {
	before := *open
	u.disclosure(id, label, open, option(options))
	u.markChanged(u.widgetID(id), before != *open)
	return *open
}

func (u *UI) disclosure(id, label string, open *bool, o DisclosureOptions) {
	icon := o.CollapsedIcon
	marker := "+   "
	if *open {
		marker = "−   "
		icon = o.ExpandedIcon
	}
	if icon != nil {
		marker = ""
	}
	if u.IconButton(id, icon, marker+label, o.Style) {
		*open = !*open
	}
}

// Select shows an inline list or a popup. It returns true on selection.
// IDs under id+"/option/" are reserved for the list items.
func (u *UI) Select(id, placeholder string, labels []string, selected *int, open *bool, options ...SelectOptions) bool {
	before := *selected
	defer func() { u.markChanged(u.widgetID(id), before != *selected) }()
	o := option(options)
	label := placeholder
	if *selected >= 0 && *selected < len(labels) {
		label = labels[*selected]
	}
	if o.Mode == SelectPopup || o.Searchable {
		return u.popupSelect(id, label, labels, selected, open, o)
	}
	u.disclosure(id, label, open, DisclosureOptions{Style: o.Style.Button})
	if !*open {
		return false
	}
	if o.Clearable && *selected >= 0 && u.Button(id+"/clear", "Clear", o.Style.Button) {
		*selected = -1
		*open = false
		u.input.focus = u.widgetID(id)
		return true
	}
	for j, s := range labels {
		hit := false
		u.Disabled(o.Disabled != nil && o.Disabled(j), func(row *UI) {
			hit = row.Radio(id+"/option/"+strconv.Itoa(j), s, *selected == j, o.Style.Choice)
		})
		if hit {
			*selected = j
			*open = false
			u.input.focus = u.widgetID(id)
			return true
		}
	}
	return false
}

// Pointer describes the primary pointer for a custom control. X and Y are
// relative to its top-left corner, including while dragging outside the rect.
type Pointer struct {
	WheelAt                    Point // local position of the last captured wheel event
	X, Y                       float32
	Hovered, Held, Clicked     bool
	DeltaX, DeltaY             float32
	WheelX, WheelY             float32
	Buttons, Pressed, Released MouseButtons
	Modifiers                  Modifiers
	Device                     PointerDevice
	DeviceID                   uint64
	Pen                        PenState
	Cancelled                  bool
	history                    *pointerFrame
}

// InteractiveCanvas adds hit testing, capture and keyboard activation to Canvas.
func (u *UI) InteractiveCanvas(id string, height float32, draw func(*Renderer, Rect, Pointer) error, options ...CanvasOptions) {
	b := u.next(height)
	u.control(u.widgetID(id), b, false)
	u.configurePointer(id, option(options))
	p := u.State(id).Pointer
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
	prev, clip := u.drawing, u.canvasClip
	u.drawing = u
	u.canvasClip = visible
	u.check(draw(u.r, b))
	u.drawing = prev
	u.canvasClip = clip
	if prev != nil {
		u.check(u.r.SetClipRect(renderClip(clip)))
	} else {
		u.check(u.r.SetClipRect(nil))
	}
}

// Panel painting may run after the region's layout handle has expired.
// Only drawing operations are available during that callback.
func (u *UI) canDraw() bool {
	return u.drawing == u || u.valid()
}
