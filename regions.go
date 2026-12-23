package goi

// Regions maps exact, application-defined names to local theme overrides.
// Treat the map and shared Styles as immutable. Overrides receive the parent
// theme by value and may replace its Styles with a private copy.
type Regions map[string]func(Theme) Theme

// Region returns the inherited theme for name. Sidebar and header colors
// supply defaults before any explicit region override.
func (t Theme) Region(name string) Theme {
	var background Color
	switch name {
	case "sidebar":
		background = t.Sidebar
	case "header", "toolbar":
		background = t.Header
	}
	if background != (Color{}) {
		t.Background, t.Panel = background, background
	}
	if t.Regions != nil {
		if apply := (*t.Regions)[name]; apply != nil {
			return apply(t)
		}
	}
	return t
}

// Region applies a named theme without painting a background or changing
// widget IDs. Use Panel inside the callback for a painted region.
func (u *UI) Region(name string, layout func(*UI)) {
	u.WithTheme(u.Theme.Region(name), layout)
}

// RegionPanel paints a named region using its local background, radius
// and padding. Use Region for a transparent scope or a custom panel.
func (u *UI) RegionPanel(name string, layout func(*UI)) {
	u.Region(name, func(v *UI) {
		t := v.Theme
		v.Panel(PanelStyle{Background: Solid(t.Background), Radius: t.Radius, Padding: t.Padding}, layout)
	})
}

func (t Theme) rowHeight() float32 { return positive(t.RowHeight, t.Height) }

// PanelColor defaults to a midpoint between window and control fills.
func (t Theme) PanelColor() Color {
	if t.Panel != (Color{}) {
		return t.Panel
	}
	a, b := t.Background, t.Surface
	avg := func(x, y byte) byte { return byte((int(x) + int(y)) / 2) }
	return Color{R: avg(a.R, b.R), G: avg(a.G, b.G), B: avg(a.B, b.B), A: avg(a.A, b.A)}
}

func (t Theme) focusColor() Color    { return colorOr(t.Focus, t.Accent) }
func (t Theme) disabledColor() Color { return colorOr(t.Disabled, t.Muted) }

// ResolvedColors returns a snapshot for custom drawing and palette previews.
// Call after applying regions. Keep the original theme for inheritance.
func (t Theme) ResolvedColors() Theme {
	t.Panel = t.PanelColor()
	t.Raised = colorOr(t.Raised, t.Surface)
	t.Sunken = colorOr(t.Sunken, t.Raised)
	t.Overlay = colorOr(t.Overlay, t.Surface)
	t.Sidebar = colorOr(t.Sidebar, t.Background)
	t.Header = colorOr(t.Header, t.Background)
	t.Border = t.borderColor()
	t.Divider = colorOr(t.Divider, t.Surface)
	t.Disabled = t.disabledColor()
	t.Focus = t.focusColor()
	t.Selection = t.selectionColor(65)
	t.OnSelection = colorOr(t.OnSelection, t.Text)
	t.OnAccent = colorOr(t.OnAccent, contrast(t.Accent))
	return t
}

func (t Theme) borderColor() Color { return colorOr(t.Border, t.Muted) }
func (t Theme) selectionColor(alpha byte) Color {
	c := t.Accent
	c.A = alpha
	return colorOr(t.Selection, c)
}
