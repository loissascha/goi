package goi

import (
	"math"
	"strconv"
)

type ToggleStyle struct {
	Background, HoverBackground                  Paint
	TrackOn, TrackOff, Knob, Text                Color
	TrackWidth, TrackHeight, KnobPadding, Radius float32
	Leading                                      bool
}

// Toggle flips value on activation and reports the change.
func (u *UI) Toggle(id, label string, value *bool, style ...ToggleStyle) bool {
	id = u.widgetID(id)
	s := styled(u.styles().Toggle, style)
	b := u.nextRow(u.Theme.Height)
	if u.preferred != nil {
		h := min(positive(s.TrackHeight, 20), b.H-4)
		u.prefer(max(h, positive(s.TrackWidth, 2*h)) + 24 + u.textWidth(label))
	}
	node := u.semanticControl(id, "switch", label, b)
	events, _, _ := u.surface(id, b, false, SurfaceStyle{Background: s.Background, HoverBackground: s.HoverBackground})
	hit := activated(events)
	if hit {
		*value = !*value
		u.markChanged(id, true)
	}
	if node != nil {
		node.Checked = *value
	}
	h := min(positive(s.TrackHeight, 20), b.H-4, (b.W-16)/2)
	if h <= 4 {
		return hit
	}
	w := min(b.W-16, max(h, positive(s.TrackWidth, 2*h)))
	track := Rect{X: b.X + b.W - w - 8, Y: b.Y + (b.H-h)/2, W: w, H: h}
	if s.Leading != (u.Direction == RightToLeft) {
		track.X = b.X + 8
		b.X += w
	}
	c := colorOr(s.TrackOff, u.Theme.Muted)
	pad := min(h/2, dimension(s.KnobPadding, 2))
	knob := Rect{X: track.X + pad, Y: track.Y + pad, W: h - 2*pad, H: h - 2*pad}
	if *value {
		c = colorOr(s.TrackOn, u.Theme.Accent)
		knob.X += w - h
	}
	u.rounded(track, dimension(s.Radius, h/2), c)
	u.rounded(knob, dimension(s.Radius, h/2), colorOr(s.Knob, u.Theme.Background))
	b.W -= track.W
	u.alignedLabel(inset(b, 12), label, colorOr(s.Text, u.Theme.Text), AlignDefault)
	return hit
}

// NumberField edits an integer in [low, high]. The buttons and Up/Down
// step by one. Enter or leaving the field normalizes the draft.
// The IDs id+"/less" and id+"/more" are reserved.
func (u *UI) NumberField(id string, value *int, low, high int, options ...NumberFieldOptions) bool {
	o := option(options)
	if low > high {
		panic("goi: inverted NumberField range")
	}
	digits := min(4, max(3, len(strconv.Itoa(low)), len(strconv.Itoa(high))))
	return numericField(u, id, value, low, high, o, max(1, o.Step), "0000"[:digits], strconv.Itoa, strconv.Atoi, nil)
}

// FloatField edits a bounded decimal. Enter, stepping or leaving commits;
// Escape restores the value at the start of the draft.
func (u *UI) FloatField(id string, value *float32, low, high float32, options ...FloatFieldOptions) bool {
	o := option(options)
	if !(low <= high) || math.IsInf(float64(low), 0) || math.IsInf(float64(high), 0) {
		panic("goi: invalid FloatField range")
	}
	precision := o.Precision
	if precision <= 0 {
		precision = -1
	} else {
		precision = min(precision, 9)
	}
	format := func(v float32) string { return strconv.FormatFloat(float64(v), 'f', -1, 32) }
	display := o.Format
	if display == nil {
		display = func(v float32) string { return strconv.FormatFloat(float64(v), 'f', precision, 32) }
	}
	parse := func(text string) (float32, error) {
		n, err := strconv.ParseFloat(text, 32)
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, strconv.ErrRange
		}
		return float32(n), err
	}
	style := NumberFieldOptions{Style: o.Style, HideButtons: o.HideButtons, Prefix: o.Prefix, Suffix: o.Suffix, DragSpeed: o.DragSpeed}
	return numericField(u, id, value, low, high, style, positive(o.Step, 1), "000.00", format, parse, display)
}

type numberDraft struct {
	text          string
	initial, last any
}

type numberDrag struct {
	id      string
	initial any
	x       float32
	delta   float64
}

// Drag on a dedicated grip so dragging across the text still selects it.
func dragNumber[T int | float32](u *UI, owner string, value *T, lo, hi T, speed float32) {
	id := owner + "/drag"
	b := u.next(u.Theme.Height)
	n := len(u.targets)
	events := u.control(id, b, false)
	u.alignedLabel(b, "↔", u.Theme.Muted, AlignCenter)
	if len(u.targets) == n {
		return
	}
	u.targets[n].slider = true
	u.targets[n].skipTab = true
	d := &u.input.numberDrag
	for _, e := range events {
		if e.press {
			*d = numberDrag{id: id, initial: *value, x: e.x}
			u.editEvent(owner, editStarted)
		}
		if d.id != id {
			continue
		}
		start, ok := d.initial.(T)
		if !ok {
			*d = numberDrag{}
			continue
		}
		if e.cancel {
			*value = start
			*d = numberDrag{}
			u.editEvent(owner, editCanceled)
			continue
		}
		if !e.drag {
			continue
		}
		step := float64(e.x-d.x) * float64(speed)
		if e.mods.Shift() {
			step *= .1
		}
		d.delta += step
		d.x = e.x
		if _, integer := d.initial.(int); integer {
			delta := math.Round(d.delta)
			switch {
			case delta >= float64(uint(hi)-uint(start)):
				*value = hi
			case -delta >= float64(uint(start)-uint(lo)):
				*value = lo
			case delta >= 0:
				*value = T(uint(start) + uint(delta))
			default:
				*value = T(uint(start) - uint(-delta))
			}
		} else {
			*value = min(hi, max(lo, T(float64(start)+d.delta)))
		}
		if e.release {
			*d = numberDrag{}
			u.editEvent(owner, editCommitted)
		}
	}
}

func numericField[T int | float32](u *UI, localID string, value *T, low, high T, o NumberFieldOptions, delta T, measure string, format func(T) string, parse func(string) (T, error), display func(T) string) bool {
	id := u.widgetID(localID)
	before := *value
	if before != before {
		*value = low
	}
	*value = min(high, max(low, *value))
	i := u.input
	if o.DragSpeed > 0 && (u.w >= 96 || i.numberDrag.id == id+"/drag") {
		cols := u.Split(Fixed(28), Flex(1))
		dragNumber(cols[0], id, value, low, high, o.DragSpeed)
		u = cols[1]
	}
	d, active := i.numbers[id]
	if active && d.last != *value {
		delete(i.numbers, id)
		active = false
	}
	draft := format(*value)
	if active {
		draft = d.text
	} else if display != nil && i.focus != id && len(i.actions[id]) == 0 {
		draft = display(*value)
	}
	original := draft
	initial := *value
	if active {
		initial = d.initial.(T)
	}
	parts := []*UI{u}
	// Reserve a stable editing width even as the draft gains digits.
	buttons := !o.HideButtons
	if buttons {
		style := styled(u.styles().TextField, []TextFieldStyle{o.Style})
		body := *u
		body.Theme.FontSize = positive(style.FontSize, u.Theme.FontSize)
		face := body.typeface()
		minimum := 2*dimension(style.Padding, 12) + face.width(measure, u.scale)
		for _, affix := range []string{o.Prefix, o.Suffix} {
			if affix != "" {
				minimum += face.width(affix, u.scale) + u.Theme.Gap
			}
		}
		buttons = u.w >= 2*(u.Theme.Height+u.Theme.Gap)+minimum
	}
	if buttons {
		parts = u.Split(Flex(1), Fixed(u.Theme.Height), Fixed(u.Theme.Height))
	}
	step := 0
	cancel := false
	for _, e := range i.actions[id] {
		cancel = cancel || e.cancel
		switch e.key {
		case keyUp:
			step++
		case keyDown:
			step--
		}
	}
	nTargets := len(u.targets)
	kind := integerField
	if display != nil {
		kind = decimalField
	}
	submit := parts[0].textField(localID, "", &draft, kind, TextFieldOptions{Style: o.Style}, o.Prefix, o.Suffix)
	// Report changes to the bound number, independently of draft text.
	delete(u.changed, id)
	if len(u.targets) > nTargets {
		u.targets[nTargets].numeric = true
	}
	edited := draft != original
	n, err := parse(draft)
	if edited && err == nil {
		*value = min(high, max(low, n))
	}
	if buttons && parts[1].Button(localID+"/less", "−") {
		step--
	}
	if buttons && parts[2].Button(localID+"/more", "+") {
		step++
	}
	normalize := submit || step != 0 || i.focus != id
	if !active && (edited || step != 0) {
		active = true
		u.editEvent(id, editStarted)
	}
	if active && (cancel || normalize && err != nil && step == 0) {
		*value = initial
		u.editEvent(id, editCanceled)
		delete(i.numbers, id)
		delete(i.histories, id)
		return u.markChanged(id, before != *value)
	}
	for step > 0 && *value < high {
		if display == nil && uint(high)-uint(*value) <= uint(delta) {
			*value = high
			break
		}
		*value += delta
		step--
	}
	for step < 0 && *value > low {
		if display == nil && uint(*value)-uint(low) <= uint(delta) {
			*value = low
			break
		}
		*value -= delta
		step++
	}
	*value = min(high, max(low, *value))
	if active && normalize {
		u.editEvent(id, editCommitted)
		delete(i.numbers, id)
		if i.focus == id {
			draft = format(*value)
			i.selection = selection{cursor: len(draft), anchor: len(draft)}
		}
	} else if active {
		if i.numbers == nil {
			i.numbers = make(map[string]numberDraft)
		}
		i.numbers[id] = numberDraft{draft, initial, *value}
	}
	return u.markChanged(id, before != *value)
}

// GroupBox is a panel with an accent heading. Without a style it has a
// transparent background, a thin Theme.Hover border and gap-based padding.
// An optional PanelStyle replaces those defaults.
func (u *UI) GroupBox(title string, layout func(*UI), style ...PanelStyle) {
	s := option(style)
	content := func(body *UI) {
		s.Heading.Text = colorOr(s.Heading.Text, body.Theme.Accent)
		body.IconLabel(s.HeadingIcon, title, s.Heading)
		if s.HeadingSeparator.A > 0 {
			body.Separator(SeparatorStyle{Color: s.HeadingSeparator})
		}
		layout(body)
	}
	if len(style) > 0 {
		u.Panel(style[0], content)
		return
	}
	// Keep the original minimum side padding even with a compact theme.
	u.panel(PanelStyle{
		Background:  Solid(Color{}),
		BorderColor: u.Theme.Hover,
		BorderWidth: 1,
		Padding:     u.Theme.Gap,
	}, max(6, u.Theme.Gap), content)
}

// SplitterOptions.MinLeft and MinRight are minimum widths in logical units.
// If they cannot both fit, their ratio determines the split.
type SplitterOptions struct {
	MinLeft, MinRight, HandleWidth, KeyboardStep float32
	HandleColor, HoverColor                      Color
	Stacked, Collapsible                         bool
	MinTop, MinBottom                            float32
	ResetFraction                                float32 // Positive enables double-click and Enter reset.
}

// Splitter starts two panes separated by a draggable divider. By default
// height is the minimum group height; Stacked clips both panes to their
// share of height. The fraction describes the left or top pane.
func (u *UI) Splitter(id string, fraction *float32, height float32, options ...SplitterOptions) []*UI {
	id = u.widgetID(id)
	before := *fraction
	o := option(options)
	if !u.valid() {
		return nil
	}
	u.finishColumns()
	gap := u.Theme.Gap
	handle := positive(o.HandleWidth, max(10, gap))
	step := positive(o.KeyboardStep, 0.02)
	extent, origin := u.w, u.x
	height = max(0, height)
	if o.Stacked {
		extent, origin = height, u.y
	}
	space := max(0, extent-handle-2*gap)
	left, right := o.MinLeft, o.MinRight
	if o.Stacked {
		left, right = o.MinTop, o.MinBottom
	}
	lo, hi := float32(0.1), float32(0.9)
	if left > 0 || right > 0 {
		left, right = max(0, left), max(0, right)
		total := max(space, left+right)
		lo, hi = left/total, 1-right/total
	}
	reset := positive(o.ResetFraction, .5)
	i := u.input
	for _, e := range u.input.actions[id] {
		if u.disabled {
			break
		}
		if e.cancel && i.sliderID == id {
			*fraction = i.sliderStart[0]
			i.sliderID = ""
			u.editEvent(id, editCanceled)
			continue
		}
		switch {
		case (e.double || e.key == keyEnter) && (o.ResetFraction > 0 || o.Collapsible):
			*fraction = reset
		case e.drag && space > 0:
			pos := e.x
			if o.Stacked {
				pos = e.y
			}
			*fraction = (pos - origin - gap - handle/2) / space
			if o.Collapsible {
				if *fraction < lo/2 {
					*fraction = 0
				}
				if *fraction > (hi+1)/2 {
					*fraction = 1
				}
			}
		case e.key == keyHome && o.Collapsible:
			*fraction = 0
		case e.key == keyEnd && o.Collapsible:
			*fraction = 1
		case e.key == keyLeft || o.Stacked && e.key == keyUp:
			*fraction -= step
		case e.key == keyRight || o.Stacked && e.key == keyDown:
			*fraction += step
		default:
			continue
		}
		if e.press {
			i.sliderID = id
			i.sliderStart[0] = before
			u.editEvent(id, editStarted)
		}
		if e.release {
			i.sliderID = ""
			u.editEvent(id, editCommitted)
		} else if !e.drag && i.sliderID != id {
			u.editEvent(id, editStarted|editCommitted)
		}
	}
	if o.Collapsible && (*fraction <= 0 || *fraction >= 1) {
		*fraction = min(1, max(0, *fraction))
	} else {
		*fraction = min(hi, max(lo, *fraction))
	}
	u.markChanged(id, *fraction != before)
	sizes := []ColumnSize{Fixed(space * (*fraction)), Fixed(handle), Fixed(space * (1 - *fraction))}
	var cols []*UI
	if o.Stacked {
		cols = u.splitVertical(height, sizes...)
		height = cols[1].AvailableHeight()
	} else {
		cols = u.Split(sizes...)
	}
	for _, pane := range []*UI{cols[0], cols[2]} {
		if pane.w == 0 || o.Stacked && pane.AvailableHeight() == 0 {
			pane.disabled = true
			pane.view = &viewport{parent: pane.view}
		}
	}
	b := cols[1].next(height)
	n := len(u.targets)
	u.controlWithHover(id, b, false, colorOr(o.HoverColor, u.Theme.Hover))
	if len(u.targets) > n {
		// Include both layout gaps without changing the painted handle.
		hit := b
		if o.Stacked {
			hit.Y -= gap
			hit.H += 2 * gap
		} else {
			hit.X -= gap
			hit.W += 2 * gap
		}
		u.targets[n].box = u.visible(hit)
		u.targets[n].slider = true
		if o.Stacked {
			u.targets[n].canvas.Cursor = CursorResizeVertical
		}
	}
	grip := Rect{X: b.X + b.W/2 - 1, Y: b.Y + b.H/3, W: min(2, b.W), H: b.H / 3}
	if o.Stacked {
		grip = Rect{X: b.X + b.W/3, Y: b.Y + b.H/2 - 1, W: b.W / 3, H: min(2, b.H)}
	}
	u.fill(grip, colorOr(o.HandleColor, u.Theme.Muted))
	return []*UI{cols[0], cols[2]}
}
