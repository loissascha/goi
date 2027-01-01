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

// FocusIndicator styles a focus mark. Pointer and keyboard settings are independent.
type FocusIndicator uint8

const (
	FocusDefault FocusIndicator = iota // Theme bar for pointer focus, accessibility ring for keyboard focus.
	FocusNone                          // Hide the focus mark.
	FocusBar                           // Draw a short accent bar at the left edge.
	FocusOutline                       // Outline the control in the accent color.
)

// Theme dimensions use logical units and scale with the display.
type Theme struct {
	FocusIndicator                                  FocusIndicator
	Typeface                                        *Typeface // nil uses Options.Font or the built-in Go font.
	Styles                                          *WidgetStyles
	Background, Surface, Hover, Accent, Text, Muted Color
	Danger, OnAccent                                Color // OnAccent defaults to contrasting black or white.
	Panel, Raised, Sunken, Overlay, Sidebar, Header Color
	Border, Divider, Disabled, Focus                Color
	Selection, OnSelection, Success, Warning        Color
	Regions                                         *Regions
	Padding, Gap, Height, FontSize                  float32
	RowHeight, BorderWidth                          float32 // Zero uses Height for rows and no control border.
	Radius                                          float32 // corner radius of control surfaces; zero for square corners
}

// TouchTheme increases small control targets and spacing for touch screens,
// including named regions. Per-widget options can still override the theme.
func TouchTheme(t Theme) Theme {
	if t.Regions != nil {
		regions := make(Regions, len(*t.Regions))
		for name, apply := range *t.Regions {
			if apply != nil {
				regions[name] = func(parent Theme) Theme { return touchMetrics(apply(parent)) }
			}
		}
		t.Regions = &regions
	}
	return touchMetrics(t)
}

func touchMetrics(t Theme) Theme {
	t.Height = max(48, t.Height)
	// Zero keeps following Height, including when a region makes it taller.
	if t.RowHeight > 0 {
		t.RowHeight = max(48, t.RowHeight)
	}
	t.Gap = max(10, t.Gap)
	t.FontSize = max(17, t.FontSize)
	if t.Styles != nil {
		s := *t.Styles
		changed := false
		for _, h := range []*float32{&s.Button.Height, &s.Tabs.Height, &s.Menu.ItemHeight,
			&s.Table.HeaderHeight, &s.Table.RowHeight, &s.List.RowHeight, &s.Tree.Rows.RowHeight} {
			if *h > 0 && *h < 48 {
				*h, changed = 48, true
			}
		}
		if changed {
			t.Styles = &s
		}
	}
	return t
}

func Dark() Theme {
	return Theme{
		Success:    Color{R: 111, G: 213, B: 145, A: 255},
		Warning:    Color{R: 249, G: 192, B: 89, A: 255},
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
	t.Success = Color{R: 17, G: 108, B: 54, A: 255}
	t.Warning = Color{R: 147, G: 83, B: 0, A: 255}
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
	trailingGap   float32 // automatic gap to exclude when measuring the stack
	scope         string
	form          *formState
	vertical      bool
	Direction     LayoutDirection // Inherited by child regions. Defaults to LeftToRight.
	children      []UI
	tracks        []measuredTrack
	preferred     *float32 // shared by scoped copies of a width-measured stack
	view          *viewport
	finished      bool
	disabled      bool
	input         *input
	*frameState
}

// All regions contribute to one ordered list of targets and one ID namespace.
type frameState struct {
	measurements        int
	inspector           *Inspector
	semantics           *semanticFrame
	accessibility       AccessibilityOptions
	dockPreview         func()
	drawPanel           func()
	inPanel             bool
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
	tipAnchor           Rect
	presentTip          func(TooltipInfo) bool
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
	// Controls without an intrinsic width (lists, sliders, editors, etc.)
	// get a stable fallback independent of the last allocation.
	u.prefer(8 * u.Theme.FontSize)
	return u.nextRow(h)
}

func (u *UI) nextRow(h float32) Rect {
	if !u.valid() {
		return Rect{}
	}
	u.finishColumns()
	r := Rect{X: u.x, Y: u.y, W: u.w, H: h}
	u.y += h + u.Theme.Gap
	u.trailingGap = u.Theme.Gap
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
	r := min(radius, b.W/2, b.H/2)
	if r <= 0 {
		u.fill(b, c)
		return
	}
	if visible != b {
		u.check(u.r.SetClipRect(renderClip(visible)))
		defer u.r.SetClipRect(nil)
	}
	u.check(u.drawPaint(Solid(c), b, r))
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
	align = u.alignment(align)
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
	if u.inspector != nil {
		u.inspectCaller(id, box)
	}
	t := target{id: id, box: box, edit: edit, full: b, parent: u.view, skipTab: b.W <= 0 || b.H <= 0}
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
	u.styledFocusMark(id, b, FocusDefault)
}

func (u *UI) styledFocusMark(id string, b Rect, indicator FocusIndicator) {
	if u.input.focus != id || u.input.keyboardFocus || u.accessibility.AlwaysShowFocus {
		return
	}
	if indicator == FocusDefault {
		indicator = u.Theme.FocusIndicator
	}
	u.drawFocusMark(b, indicator)
}

func (u *UI) drawFocusMark(b Rect, indicator FocusIndicator) {
	switch indicator {
	case FocusNone:
		return
	case FocusOutline:
		u.border(b, 0, 2, u.Theme.focusColor())
	default:
		u.fill(Rect{X: b.X + 2, Y: b.Y + b.H/4, W: 2, H: b.H / 2}, u.Theme.focusColor())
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

func (u *UI) choice(id, label string, selected *bool, radio, mixed bool, style []ChoiceStyle) bool {
	id = u.widgetID(id)
	s := styled(u.styles().Choice, style)
	b := u.nextRow(u.Theme.Height)
	role := "checkbox"
	if radio {
		role = "radio"
	}
	node := u.semanticControl(id, role, label, b)
	events, _, _ := u.surface(id, b, false, SurfaceStyle{Background: s.Background, HoverBackground: s.HoverBackground})
	hit := activated(events)
	if hit {
		u.markChanged(id, !radio || !*selected)
		*selected = radio || !*selected
	}
	if node != nil {
		node.Checked = *selected
		node.Mixed = mixed && !hit
	}
	pad := dimension(s.Padding, 10)
	size := min(b.H, positive(s.IndicatorSize, 16))
	dx := pad + size + dimension(s.Gap, 10)
	if u.preferred != nil {
		width := pad + size + 4
		if label != "" {
			width = dx + u.textWidth(label) + 4
		}
		u.prefer(width)
	}
	if b.W < pad+size {
		return hit
	}
	box := Rect{X: b.X + pad, Y: b.Y + (b.H-size)/2, W: size, H: size}
	box.X = u.rowX(b, box.X, size)
	radius := float32(3)
	if radio {
		radius = size / 2
	}
	radius = dimension(s.IndicatorRadius, radius)
	border := min(size/2, dimension(s.BorderWidth, 2))
	if border > 0 {
		u.rounded(box, radius, colorOr(s.BorderColor, u.Theme.borderColor()))
	}
	box.X += border
	box.Y += border
	box.W -= 2 * border
	box.H -= 2 * border
	if mixed && !hit {
		u.rounded(box, radius, colorOr(s.IndicatorColor, u.Theme.Surface))
		u.fill(Rect{X: box.X + box.W*.15, Y: box.Y + box.H*.4, W: box.W * .7, H: box.H * .2}, colorOr(s.SelectedColor, u.Theme.Accent))
	} else if *selected {
		u.rounded(box, radius, colorOr(s.SelectedColor, u.Theme.Accent))
		if s.CheckIcon != nil {
			u.tintIcon(s.CheckIcon, box, u.Theme.Background)
		}
	} else {
		u.rounded(box, radius, colorOr(s.IndicatorColor, u.Theme.Surface))
	}
	if u.Direction == RightToLeft {
		b.X += 4
	} else {
		b.X += dx
	}
	b.W -= dx + 4
	u.alignedLabel(b, label, colorOr(s.Text, u.Theme.Text), AlignDefault)
	return hit
}

func (u *UI) Checkbox(id, label string, value *bool, style ...ChoiceStyle) bool {
	return u.choice(id, label, value, false, false, style)
}

// MixedCheckbox shows a dash when the selection has differing values.
// Activation resolves mixed to true. Apply the result to the selection.
func (u *UI) MixedCheckbox(id, label string, value *bool, mixed bool, style ...ChoiceStyle) bool {
	if !mixed {
		return u.Checkbox(id, label, value, style...)
	}
	off := false
	if !u.choice(id, label, &off, false, true, style) {
		return false
	}
	*value = true
	return true
}

// Radio returns true on activation. Store the selected option in application state.
func (u *UI) Radio(id, label string, selected bool, style ...ChoiceStyle) bool {
	return u.choice(id, label, &selected, true, false, style)
}

// TextField edits a single line. Enter returns true for submission.
func (u *UI) TextField(id, placeholder string, value *string, options ...TextFieldOptions) bool {
	return u.textField(id, placeholder, value, plainField, option(options), "", "")
}

type fieldKind uint8

const (
	plainField fieldKind = iota
	integerField
	decimalField
)

func (u *UI) textField(id, placeholder string, value *string, kind fieldKind, o TextFieldOptions, prefix, suffix string) bool {
	id = u.widgetID(id)
	before := *value
	b := u.nextRow(u.Theme.Height)
	node := u.semanticControl(id, "text", placeholder, b)
	submit := false
	style, events := u.field(id, b, o.Style, o.ReadOnly)
	if u.finished {
		return false
	}
	if u.form != nil && kind == plainField && !o.ReadOnly && !u.disabled && len(u.targets) > 0 {
		if t := &u.targets[len(u.targets)-1]; t.id == id {
			t.form = u.form.group
		}
	}
	body := *u
	u = &body
	u.Theme.FontSize = positive(style.FontSize, u.Theme.FontSize)
	face := u.typeface()
	if u.preferred != nil {
		width := 2*style.Padding + max(8*u.Theme.FontSize, u.textWidth(placeholder))
		affixWidth := func(text string, icon *Icon) float32 {
			if icon != nil {
				return min(u.Theme.FontSize, b.H) + u.Theme.Gap
			}
			if text != "" {
				return u.textWidth(text) + u.Theme.Gap
			}
			return 0
		}
		width += affixWidth(prefix, o.LeadingIcon) + affixWidth(suffix, o.TrailingIcon)
		if o.Clearable && !o.ReadOnly {
			width += affixWidth("×", nil)
		}
		u.prefer(width)
	}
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
	sel, _ := u.input.fieldSelection(id, *value, o.Editor)
	if !o.Password {
		u.readerSelection(id, *value, &sel)
	}
	noHistory := o.Password || o.ReadOnly
	u.input.history(id, *value, noHistory)
	for _, e := range events {
		if u.input.restore(id, value, &sel, e, noHistory) {
			continue
		}
		snapshot := editSnapshot{*value, sel}
		if e.drag {
			if e.handle == 0 && contains(clear, e.x, e.y) {
				if e.click {
					*value = ""
					sel = selection{}
					u.input.record(id, snapshot, *value, sel, e, noHistory)
				}
				continue
			}
			display := fieldText(*value, o.Password)
			pos := face.advanceTo(display, e.x-b.X+sel.offset-u.fieldOffset(display, b, style.Align), u.scale, u.input.textHitFraction(id, e))
			if o.Password {
				count := utf8.RuneCountInString(display[:pos])
				pos = 0
				for range count {
					_, n := utf8.DecodeRuneInString((*value)[pos:])
					pos += n
				}
				pos = clusterFloor(*value, pos)
			}
			u.input.selectAt(id, &sel, *value, pos, e, o.Password || kind != plainField)
		} else if e.key == keyEnter {
			submit = !o.ReadOnly
		} else if !o.Password && sel.visualMove(face, *value, 0, e) {
			continue
		} else {
			old, prev := *value, sel
			sel.fieldEdit(value, e, copyText, false, o.ReadOnly, o.MaxLength)
			if kind == integerField && *value != "" && *value != "-" {
				if _, err := strconv.Atoi(*value); err != nil {
					*value, sel = old, prev
				}
			}
			u.input.record(id, snapshot, *value, sel, e, noHistory)
		}
	}
	if o.Editor != nil {
		o.Editor.Select(sel.anchor, sel.cursor)
	}
	if node != nil {
		node.ReadOnly, node.Password = o.ReadOnly, o.Password
		if !o.Password {
			node.Value = *value
			node.Anchor, node.Cursor = sel.anchor, sel.cursor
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
	var caretX float32
	if u.input.focus == id {
		caretAt := func(pos int) float32 {
			if o.Password {
				return face.width(fieldText((*value)[:pos], true), u.scale)
			}
			return face.caretAt(*value, pos, u.scale)
		}
		caret := caretAt(sel.cursor)
		// Keep the visible range stable while selecting backwards in a long field.
		margin := max(2, style.CaretWidth)
		offset = max(0, min(caret, sel.offset), caret-b.W+margin)
		if offset > 0 {
			offset = min(offset, max(0, face.width(fieldText(*value, o.Password), u.scale)-b.W+margin))
		}
		sel.offset = offset
		caretX = b.X + caret - offset
		u.input.passwordEditor = ""
		if o.Password {
			u.input.passwordEditor = id
		}
		u.input.editor, u.input.selection = id, sel
		if u.input.wantHandles {
			if !o.Password && !o.ReadOnly && len(*value) <= 16<<10 {
				u.input.imePreview.Available = Backend == "goiios"
				u.input.imePreview.Text = *value
				u.input.imePreview.Anchor, u.input.imePreview.Cursor = sel.anchor, sel.cursor
			}
			u.setTextHandles(*value, sel, o.ReadOnly, o.Password, func(pos int) Rect {
				x := caretAt(pos) - offset
				if x < 0 || x > b.W {
					return Rect{}
				}
				return Rect{X: b.X + x, Y: b.Y + 6, W: 1, H: b.H - 12}
			})
		}
		if b.W >= margin {
			if sel.cursor != sel.anchor {
				paint := func(a, z float32) {
					left, right := max(0, a-offset), min(b.W, z-offset)
					if right > left {
						u.fill(Rect{X: b.X + left, Y: b.Y + 5, W: right - left, H: b.H - 10}, style.Selection)
					}
				}
				if o.Password {
					other := caretAt(sel.anchor)
					paint(min(caret, other), max(caret, other))
				} else if l := face.shaped(*value); l != nil {
					l.ranges(min(sel.anchor, sel.cursor), max(sel.anchor, sel.cursor), u.scale, paint)
				} else {
					other := caretAt(sel.anchor)
					paint(min(caret, other), max(caret, other))
				}
			}
			if !o.ReadOnly {
				u.fill(Rect{X: b.X + caret - offset, Y: b.Y + 6, W: style.CaretWidth, H: b.H - 12}, style.Caret)
			}
		}
	}
	if node != nil && !o.Password && *value != "" {
		readerLine(node, face, *value, 0, face.shaped(*value), b, u.scale, offset)
	}
	u.label(b, s, c, offset)
	if !o.ReadOnly && u.input.focus == id {
		u.drawPreedit(id, b, caretX, o.Password)
	}
	if kind != integerField {
		u.markChanged(id, before != *value)
	}
	if submit && kind == plainField && u.form != nil && u.canFocus() {
		u.form.submit = true
	}
	return submit
}

type SliderStyle struct {
	Track, FilledTrack                                Paint
	Thumb                                             Color
	TrackHeight, ThumbWidth, ThumbHeight, ThumbRadius float32
}

type SliderOptions struct {
	Style                       SliderStyle
	Step                        float32
	ShowValue, ShowTicks        bool
	Format                      func(float32) string
	Vertical, Bipolar, Editable bool
	Height                      float32 // Vertical track region, default 160.
	Scale                       SliderScale
	SnapPoints                  []float32 // Magnetize drags within six logical pixels.
	DefaultValue                *float32  // Double-click reset; nil leaves it disabled.
}

func (u *UI) Slider(id string, value *float32, low, high float32, options ...SliderOptions) bool {
	return u.slider(id, value, nil, low, high, option(options))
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
	u.fill(inset(u.nextRow(positive(s.Thickness, 1)), max(0, s.Inset)), colorOr(s.Color, colorOr(u.Theme.Divider, u.Theme.Surface)))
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
	u.prefer(height)
	b := u.nextRow(height)
	u.control(u.widgetID(id), b, false)
	u.configurePointer(id, option(options))
	p := u.State(id).Pointer
	u.canvas(b, func(r *Renderer, b Rect) error { return draw(r, b, p) })
}

// Canvas reserves space and clips renderer draws to it. Coordinates are window-relative.
// The renderer and its native handles are borrowed. Restore changed render state.
func (u *UI) Canvas(height float32, draw func(*Renderer, Rect) error) {
	u.prefer(height)
	u.canvas(u.nextRow(height), draw)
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
	u.check(setCanvasClip(u.r, visible))
	prev, clip := u.drawing, u.canvasClip
	u.drawing = u
	u.canvasClip = visible
	u.check(draw(u.r, b))
	u.drawing = prev
	u.canvasClip = clip
	if prev != nil {
		u.check(setCanvasClip(u.r, clip))
	} else {
		u.check(u.r.SetClipRect(nil))
	}
}

// Panel painting may run after the region's layout handle has expired.
// Only drawing operations are available during that callback.
func (u *UI) canDraw() bool {
	return u.drawing == u || u.valid()
}
