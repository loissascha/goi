package goi

// Tool is an action in a Toolbar. IDs also work with State and Popover.
type Tool struct {
	ID, Label, Tooltip string
	Icon               *Icon
	Shortcut           Shortcut
	Width              float32
	Active, Disabled   bool
}

// Toolbar wraps buttons onto additional rows as needed. It returns the
// activated tool's ID, or an empty string. Give each tool a unique widget ID.
func (u *UI) Toolbar(tools []Tool, style ...ButtonStyle) string {
	if !u.valid() || len(tools) == 0 {
		return ""
	}
	s := styled(u.styles().Button, style)
	s.Ellipsis = true
	if s.Align == AlignDefault {
		s.Align = AlignCenter
	}
	h := positive(s.Height, u.Theme.Height)
	row := u.next(h)
	x := row.X
	var fired string
	for _, tool := range tools {
		w := tool.Width
		if w <= 0 {
			w = u.typeface().width(tool.Label, u.scale) + 2*dimension(s.Padding, 12)
			if tool.Icon != nil {
				w += positive(s.IconSize, u.Theme.FontSize) + dimension(s.IconGap, u.Theme.Gap)
			}
			if tool.Label == "" {
				w = h
			}
		}
		w = min(w, row.W)
		if x > row.X && x+w > row.X+row.W {
			row = u.next(h)
			x = row.X
		}
		child := u.child(x, row.Y, w, row.Y+h, u.view)
		child.Disabled(tool.Disabled, func(v *UI) {
			button := s
			if tool.Active {
				button.Background = Solid(v.Theme.Accent)
				button.Text = v.Theme.Background
				button.HoverText, button.PressedText = v.Theme.Text, v.Theme.Text
			}
			clicked := v.IconButton(tool.ID, tool.Icon, tool.Label, button)
			if tool.Tooltip != "" {
				v.Tooltip(tool.ID, tool.Tooltip)
			}
			if v.Shortcut(tool.Shortcut.Mods, tool.Shortcut.Key) || clicked {
				fired = tool.ID
			}
		})
		x += w + u.Theme.Gap
	}
	return fired
}

type StatusItem struct {
	Text  string
	Icon  *Icon
	Width ColumnSize // Defaults to Flex(1).
	Align TextAlign
	Color Color
}

// StatusBar displays one row of ellipsized messages. Place it in the last
// track of SplitVertical to pin it below scrolling content.
func (u *UI) StatusBar(items ...StatusItem) {
	if len(items) == 0 {
		return
	}
	b := u.next(u.Theme.Height)
	u.rounded(b, u.Theme.Radius, u.Theme.Surface)
	cols := make([]TableColumn, len(items))
	for j, item := range items {
		cols[j].Width = item.Width
	}
	for j, cell := range tableCells(b, cols, u.Theme.Gap) {
		item := items[j]
		u.iconLabel(cell.bounds(b), item.Icon, item.Text, LabelStyle{Text: colorOr(item.Color, u.Theme.Muted), Align: item.Align, Ellipsis: true})
	}
}

// PropertyGroup scopes child IDs to a collapsible inspector section.
func (u *UI) PropertyGroup(id, title string, open *bool, layout func(*UI)) {
	if u.Disclosure(id, title, open) {
		u.Scope(id, layout)
	}
}

// Property aligns an editor with a label. On narrow panes the label stacks
// above the editor. A zero labelWidth uses one third of the available width.
func (u *UI) Property(label string, labelWidth float32, editor func(*UI)) {
	w := positive(labelWidth, u.w/3)
	left, right := u, u
	if u.w >= w+u.Theme.Gap+120 {
		parts := u.Split(Fixed(w), Flex(1))
		left, right = parts[0], parts[1]
	}
	left.Label(label, LabelStyle{Text: u.Theme.Muted, Ellipsis: true})
	editor(right)
	u.finishColumns()
}
