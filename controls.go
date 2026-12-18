package goi

import "strconv"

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
	b := u.next(u.Theme.Height)
	events, _, _ := u.surface(id, b, false, SurfaceStyle{Background: s.Background, HoverBackground: s.HoverBackground})
	hit := activated(events)
	if hit {
		*value = !*value
		u.markChanged(id, true)
	}
	h := min(positive(s.TrackHeight, 20), b.H-4, (b.W-16)/2)
	if h <= 4 {
		return hit
	}
	w := min(b.W-16, max(h, positive(s.TrackWidth, 2*h)))
	track := Rect{X: b.X + b.W - w - 8, Y: b.Y + (b.H-h)/2, W: w, H: h}
	if s.Leading {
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
	u.label(inset(b, 12), label, colorOr(s.Text, u.Theme.Text), 0)
	return hit
}

// NumberField edits an integer in [low, high]. The buttons and Up/Down
// step by one. Enter or leaving the field normalizes the draft.
// The IDs id+"/less" and id+"/more" are reserved.
func (u *UI) NumberField(id string, value *int, low, high int, options ...NumberFieldOptions) bool {
	localID := id
	id = u.widgetID(id)
	o := option(options)
	if low > high {
		panic("goi: inverted NumberField range")
	}
	before := *value
	*value = min(high, max(low, *value))
	i := u.input
	draft := strconv.Itoa(*value)
	if i.numberID == id && i.numberValue == *value {
		draft = i.numberDraft
	}
	parts := []*UI{u}
	// Reserve a stable editing width even as the draft gains digits.
	buttons := !o.HideButtons
	if buttons {
		style := styled(u.styles().TextField, []TextFieldStyle{o.Style})
		body := *u
		body.Theme.FontSize = positive(style.FontSize, u.Theme.FontSize)
		face := body.typeface()
		digits := min(4, max(3, len(strconv.Itoa(low)), len(strconv.Itoa(high))))
		minimum := 2*dimension(style.Padding, 12) + face.width("0000"[:digits], u.scale)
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
	for _, e := range i.actions[id] {
		switch e.key {
		case keyUp:
			step++
		case keyDown:
			step--
		}
	}
	submit := parts[0].textField(localID, "", &draft, true, TextFieldOptions{Style: o.Style}, o.Prefix, o.Suffix)
	if n, err := strconv.Atoi(draft); err == nil {
		*value = min(high, max(low, n))
	}
	if buttons && parts[1].Button(localID+"/less", "−") {
		step--
	}
	if buttons && parts[2].Button(localID+"/more", "+") {
		step++
	}
	normalize := submit || step != 0
	delta := max(1, o.Step)
	for step > 0 && *value < high {
		if uint(high)-uint(*value) <= uint(delta) {
			*value = high
			break
		}
		*value += delta
		step--
	}
	for step < 0 && *value > low {
		if uint(*value)-uint(low) <= uint(delta) {
			*value = low
			break
		}
		*value -= delta
		step++
	}
	if i.focus == id {
		if normalize {
			draft = strconv.Itoa(*value)
			i.selection = selection{cursor: len(draft), anchor: len(draft)}
		}
		i.numberID, i.numberDraft, i.numberValue = id, draft, *value
	} else if i.numberID == id {
		i.numberID = ""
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
}

// Splitter starts two columns separated by a draggable divider. height
// sets the minimum group height and the divider's hit area. The left
// fraction is clamped to 0.1–0.9. Left and Right adjust it by 2%.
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
	space := max(0, u.w-handle-2*gap)
	for _, e := range u.input.actions[id] {
		switch {
		case e.drag && space > 0:
			*fraction = (e.x - u.x - gap - handle/2) / space
		case e.key == keyLeft:
			*fraction -= step
		case e.key == keyRight:
			*fraction += step
		}
	}
	lo, hi := float32(0.1), float32(0.9)
	if o.MinLeft > 0 || o.MinRight > 0 {
		left, right := max(0, o.MinLeft), max(0, o.MinRight)
		total := max(space, left+right)
		lo, hi = left/total, 1-right/total
	}
	*fraction = min(hi, max(lo, *fraction))
	u.markChanged(id, *fraction != before)
	cols := u.Split(Fixed(space*(*fraction)), Fixed(handle), Fixed(space*(1-*fraction)))
	b := cols[1].next(max(0, height))
	n := len(u.targets)
	u.controlWithHover(id, b, false, colorOr(o.HoverColor, u.Theme.Hover))
	if len(u.targets) > n {
		u.targets[n].slider = true
	}
	u.fill(Rect{X: b.X + b.W/2 - 1, Y: b.Y + b.H/3, W: min(2, b.W), H: b.H / 3}, colorOr(o.HandleColor, u.Theme.Muted))
	return []*UI{cols[0], cols[2]}
}
