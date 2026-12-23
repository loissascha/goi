package goi

import "reflect"

// WidgetStyles holds optional application defaults. Attach it to Theme.Styles.
// Treat a shared sheet as immutable; copy it to change one region's defaults.
type WidgetStyles struct {
	Surface   SurfaceStyle
	Label     LabelStyle
	Icon      IconStyle
	Button    ButtonStyle
	Choice    ChoiceStyle
	Toggle    ToggleStyle
	TextField TextFieldStyle
	Slider    SliderStyle
	Progress  ProgressStyle
	Separator SeparatorStyle
	Spinner   SpinnerStyle
	Table     TableStyle
	List      ListStyle
	Tree      TreeStyle
	Scrollbar ScrollbarStyle
	Tabs      TabsStyle
	Menu      MenuStyle
}

var emptyStyles WidgetStyles

func (u *UI) styles() *WidgetStyles {
	if u.Theme.Styles != nil {
		return u.Theme.Styles
	}
	return &emptyStyles
}

func option[T any](opts []T) (v T) {
	if len(opts) > 0 {
		return opts[0]
	}
	return
}

// Style fields are atomic (in particular, a Color or Paint is never merged
// channel by channel). Only pay for field inspection when combining layers.
func styled[T any](base T, opts []T) T {
	if len(opts) == 0 {
		return base
	}
	// Keep the default path out of the reflective merge: taking the
	// address of base there causes a heap allocation even for no options.
	return mergeStyle(base, opts[0])
}

func mergeStyle[T any](base, override T) T {
	v := reflect.ValueOf(&base).Elem()
	if v.IsZero() {
		return override
	}
	src := reflect.ValueOf(override)
	for i := 0; i < v.NumField(); i++ {
		if !src.Field(i).IsZero() {
			v.Field(i).Set(src.Field(i))
		}
	}
	return base
}

func colorOr(c, fallback Color) Color {
	if c == (Color{}) {
		return fallback
	}
	return c
}

func paintOr(p, fallback Paint) Paint {
	if p.kind == 0 {
		return fallback
	}
	return p
}

func positive(v, fallback float32) float32 {
	if v > 0 {
		return v
	}
	return fallback
}

// Optional insets and radii: zero inherits, negative explicitly removes.
func dimension(v, fallback float32) float32 {
	if v == 0 {
		return fallback
	}
	return max(0, v)
}

// WithTheme lays out a stack with a local theme, without a panel or extra spacing.
func (u *UI) WithTheme(theme Theme, layout func(*UI)) {
	if !u.valid() {
		return
	}
	u.finishColumns()
	body := *u
	body.Theme = theme
	layout(&body)
	body.finishColumns()
	body.finished = true
	if body.y != u.y {
		u.y, u.trailingGap = body.y, body.trailingGap
		if body.trailingGap != 0 || body.Theme.Gap == 0 {
			u.y, u.trailingGap = body.y-body.trailingGap+u.Theme.Gap, u.Theme.Gap
		}
	}
}

// Disabled keeps the layout and IDs of a group but excludes it from input,
// including actions queued before the group became disabled.
func (u *UI) Disabled(disabled bool, layout func(*UI)) {
	if !disabled || u.disabled {
		u.WithTheme(u.Theme, layout)
		return
	}
	t := u.Theme
	t.Text, t.Accent = t.disabledColor(), t.disabledColor()
	u.WithTheme(t, func(body *UI) {
		body.disabled = true
		// Isolate input while retaining the last scroll positions.
		body.input = &input{x: -1e30, y: -1e30, views: u.input.views, clock: u.input.clock}
		layout(body)
	})
}

// Space advances the layout by exactly height additional logical units.
func (u *UI) Space(height float32) {
	if !u.valid() {
		return
	}
	u.finishColumns()
	u.y += max(0, height)
}

func (u *UI) paintBox(b Rect, p Paint, radius float32) {
	if p.kind == 0 {
		return
	}
	if p.kind == solidPaint {
		u.rounded(b, radius, p.from)
		return
	}
	u.canvas(b, func(_ *Renderer, b Rect) error { return u.drawPaint(p, b, radius) })
}

func (u *UI) border(b Rect, radius, width float32, c Color) {
	if width > 0 && c.A > 0 {
		u.canvas(b, func(_ *Renderer, b Rect) error { return u.panelBorder(b, radius, width, c) })
	}
}

// SurfaceStyle controls a widget's interactive background and outline.
type SurfaceStyle struct {
	FocusIndicator                                 FocusIndicator
	Background, HoverBackground, PressedBackground Paint
	BorderColor                                    Color
	BorderWidth, Radius                            float32
}

func (u *UI) surface(id string, b Rect, edit bool, s SurfaceStyle) (events []action, hover, pressed bool) {
	if u.Theme.Styles != nil {
		s = styled(u.styles().Surface, []SurfaceStyle{s})
	}
	box, ok := u.registerControl(id, b, edit)
	if !ok {
		return nil, false, false
	}
	pressed = u.input.capture == id
	hover = pressed || contains(box, u.input.x, u.input.y)
	p := paintOr(s.Background, Solid(colorOr(u.Theme.Raised, u.Theme.Surface)))
	if hover {
		p = paintOr(s.HoverBackground, Solid(u.Theme.Hover))
	}
	if pressed {
		p = paintOr(s.PressedBackground, p)
	}
	r := dimension(s.Radius, u.Theme.Radius)
	u.paintBox(b, p, r)
	u.border(b, r, dimension(s.BorderWidth, u.Theme.BorderWidth), colorOr(s.BorderColor, u.Theme.borderColor()))
	u.styledFocusMark(id, b, s.FocusIndicator)
	return u.input.actions[id], hover, pressed
}
