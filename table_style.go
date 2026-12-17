package goi

// TableStyle overrides the theme for one table. Unset paints inherit defaults;
// Solid(Color{}) explicitly disables a fill. Separators are off by default.
type TableStyle struct {
	HeaderBackground Paint
	HeaderText       Color   // Defaults to Theme.Accent.
	HeaderHeight     float32 // Defaults to Theme.Height.
	HeaderSeparator  Color

	AlternateBackground Paint   // Applied to odd row indices.
	HoverBackground     Paint   // Defaults to Theme.Hover.
	RowHeight           float32 // Defaults to Theme.Height.

	SelectionBackground    Paint
	SelectionText          Color // Defaults to Theme.Text.
	SelectionIndicator     Color // Defaults to Theme.Accent.
	HideSelectionIndicator bool

	RowSeparator, ColumnSeparator Color
	SeparatorWidth                float32 // Defaults to 1 logical unit.
	CellPadding                   float32 // Horizontal inset; zero defaults to 10, negative removes it.
}

func (s TableStyle) resolve(t Theme) TableStyle {
	if s.HeaderText == (Color{}) {
		s.HeaderText = t.Accent
	}
	if s.HeaderHeight <= 0 {
		s.HeaderHeight = t.Height
	}
	if s.RowHeight <= 0 {
		s.RowHeight = t.Height
	}
	if s.HoverBackground.kind == 0 {
		s.HoverBackground = Solid(t.Hover)
	}
	if s.SelectionBackground.kind == 0 {
		c := t.Accent
		c.A = 65
		s.SelectionBackground = Solid(c)
	}
	if s.SelectionText == (Color{}) {
		s.SelectionText = t.Text
	}
	if s.SelectionIndicator == (Color{}) {
		s.SelectionIndicator = t.Accent
	}
	if s.SeparatorWidth <= 0 {
		s.SeparatorWidth = 1
	}
	if s.CellPadding == 0 {
		s.CellPadding = 10
	}
	s.CellPadding = max(0, s.CellPadding)
	return s
}
