package goi

// TableStyle overrides the theme for one table. Unset paints inherit defaults;
// Solid(Color{}) explicitly disables a fill. Separators are off by default.
type TableStyle struct {
	FocusIndicator   FocusIndicator // Outer DataGrid pointer focus mark.
	KeyboardFocus    FocusIndicator // Outer DataGrid keyboard and D-pad mark.
	HeaderBackground Paint
	HeaderText       Color   // Defaults to Theme.Accent.
	HeaderHeight     float32 // Defaults to Theme.Height.
	HeaderSeparator  Color

	AlternateBackground Paint   // Applied to odd row indices.
	HoverBackground     Paint   // Defaults to Theme.Hover.
	RowHeight           float32 // Defaults to Theme.RowHeight, then Theme.Height.

	SelectionBackground    Paint
	SelectionText          Color // Defaults to Theme.OnSelection, then Theme.Text.
	SelectionIndicator     Color // Defaults to Theme.Accent.
	HideSelectionIndicator bool
	HideScrollbar          bool // Both axes for DataGrid.

	RowSeparator, ColumnSeparator Color
	SeparatorWidth                float32 // Defaults to 1 logical unit.
	CellPadding                   float32 // Horizontal inset; zero defaults to 10, negative removes it.
}

func (s TableStyle) resolve(t Theme) TableStyle {
	if t.Header != (Color{}) {
		s.HeaderBackground = paintOr(s.HeaderBackground, Solid(t.Header))
	}
	if s.HeaderText == (Color{}) {
		s.HeaderText = t.Accent
	}
	if s.HeaderHeight <= 0 {
		s.HeaderHeight = t.Height
	}
	if s.RowHeight <= 0 {
		s.RowHeight = t.rowHeight()
	}
	if s.HoverBackground.kind == 0 {
		s.HoverBackground = Solid(t.Hover)
	}
	if s.SelectionBackground.kind == 0 {
		s.SelectionBackground = Solid(t.selectionColor(65))
	}
	if s.SelectionText == (Color{}) {
		s.SelectionText = colorOr(t.OnSelection, t.Text)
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
