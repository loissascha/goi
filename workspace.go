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
	row := u.nextRow(h)
	natural := float32(len(tools)-1) * u.Theme.Gap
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
		natural += w
		w = min(w, row.W)
		if x > row.X && x+w > row.X+row.W {
			row = u.nextRow(h)
			x = row.X
		}
		child := u.child(u.rowX(row, x, w), row.Y, w, row.Y+h, u.view)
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
	u.prefer(natural)
	return fired
}

// ConfiguredToolbar shows tools in application-supplied ID order. A nil
// order shows all tools; an empty non-nil order hides all buttons. Unknown
// and repeated entries are ignored. Hidden tools retain their shortcuts.
func (u *UI) ConfiguredToolbar(tools []Tool, order []string, style ...ButtonStyle) string {
	if !u.valid() {
		return ""
	}
	if order == nil {
		return u.Toolbar(tools, style...)
	}
	available := make(map[string]Tool, len(tools))
	for _, tool := range tools {
		available[tool.ID] = tool
	}
	visible := make([]Tool, 0, min(len(tools), len(order)))
	for _, id := range order {
		if tool, ok := available[id]; ok {
			visible = append(visible, tool)
			delete(available, id)
		}
	}
	if fired := u.Toolbar(visible, style...); fired != "" {
		return fired
	}
	for _, tool := range tools {
		if _, hidden := available[tool.ID]; hidden && !tool.Disabled && u.Shortcut(tool.Shortcut.Mods, tool.Shortcut.Key) {
			return tool.ID
		}
	}
	return ""
}

// SidebarState stores a preferred share of the usable width for the sidebar.
// Toggle Hidden to reclaim its space without losing the preferred fraction.
type SidebarState struct {
	Hidden   bool
	Fraction float32
}

type SidebarOptions struct {
	Left                   bool // Place the sidebar on the left instead of the right.
	MinContent, MinSidebar float32
	DefaultFraction        float32 // Defaults to 0.3. Double-click or Enter resets.
}

// Sidebar returns the main content first and the sidebar second, regardless
// of placement. The sidebar is nil when hidden. Both panes are clipped to
// height. Populate them before resuming the parent, as with Split.
func (u *UI) Sidebar(id string, state *SidebarState, height float32, options ...SidebarOptions) (body, side *UI) {
	if !u.valid() {
		return nil, nil
	}
	o := option(options)
	row := u.splitVertical(max(0, height), Flex(1))[0]
	if state.Hidden {
		return row, nil
	}
	reset := o.DefaultFraction
	if !(reset > 0 && reset < 1) {
		reset = .3
	}
	if !(state.Fraction > 0 && state.Fraction < 1) {
		state.Fraction = reset
	}
	fraction := state.Fraction
	left, right := positive(o.MinSidebar, 120), positive(o.MinContent, 160)
	if !o.Left {
		left, right = right, left
		fraction, reset = 1-fraction, 1-reset
	}
	panes := row.Splitter(id, &fraction, height, SplitterOptions{MinLeft: left, MinRight: right, ResetFraction: reset})
	body, side = panes[1], panes[0]
	if !o.Left {
		body, side = side, body
		fraction = 1 - fraction
	}
	// A temporary width constraint must not overwrite the user's preference.
	handle := row.State(id)
	if handle.EditStarted || handle.EditCommitted || handle.EditCanceled || handle.Pressed && handle.Changed {
		state.Fraction = fraction
	}
	return body, side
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
	b := u.nextRow(u.Theme.Height)
	u.rounded(b, u.Theme.Radius, u.Theme.Surface)
	var natural naturalTracks
	cols := make([]TableColumn, len(items))
	for j, item := range items {
		cols[j].Width = u.labelColumn(&natural, item.Width, item.Icon, item.Text, b.H, u.Theme.Gap, false)
	}
	u.prefer(natural.width(len(items), 0))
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
