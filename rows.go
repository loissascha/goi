package goi

// AutoHeight sizes GridView, ListCollection, TreeCollection, ListView and
// ListItems to their rows. The enclosing scroll area or window scrolls them.
const AutoHeight = -1

// ListStyle controls rows in a list, tree or grid.
type ListStyle struct {
	FocusIndicator                                            FocusIndicator
	KeyboardFocus                                             FocusIndicator // Outer collection keyboard and D-pad mark. Defaults to the accessibility ring.
	AlternateBackground, HoverBackground, SelectionBackground Paint
	SelectionText, SelectionIndicator, RowSeparator           Color
	HideSelectionIndicator                                    bool
	HideScrollbar                                             bool
	RowHeight, Padding, SeparatorWidth                        float32
	Align                                                     TextAlign
}

func (s ListStyle) resolve(t Theme) TableStyle {
	return TableStyle{AlternateBackground: s.AlternateBackground, HoverBackground: s.HoverBackground,
		SelectionBackground: s.SelectionBackground, SelectionText: s.SelectionText, SelectionIndicator: s.SelectionIndicator,
		HideSelectionIndicator: s.HideSelectionIndicator, RowSeparator: s.RowSeparator, RowHeight: s.RowHeight,
		CellPadding: s.Padding, SeparatorWidth: s.SeparatorWidth}.resolve(t)
}

// Keep the list surface steady while individual rows respond to hover.
func (u *UI) listSurface(id string, b Rect, focus FocusIndicator) []action {
	base := paintOr(u.styles().Surface.Background, Solid(u.Theme.Surface))
	events, _, _ := u.surface(id, b, false, SurfaceStyle{
		FocusIndicator: focus, Background: base, HoverBackground: base, PressedBackground: base,
	})
	return events
}

type ListItem struct {
	Label, Subtitle string
	Icon            *Icon
	Disabled        bool
}

// ListView displays a scrollable single-selection list. Use -1 for no
// selection. It returns true when the selected index changes.
// Pass [AutoHeight] as height to fit all rows and let the parent scroll.
func (u *UI) ListView(id string, labels []string, selected *int, height float32, style ...ListStyle) bool {
	return u.list(id, len(labels), func(i int) ListItem { return ListItem{Label: labels[i]} }, selected, height, style)
}

// ListItems is the rich item counterpart of ListView. Selection remains an index.
// Pass [AutoHeight] as height to fit all rows and let the parent scroll.
func (u *UI) ListItems(id string, items []ListItem, selected *int, height float32, style ...ListStyle) bool {
	return u.list(id, len(items), func(i int) ListItem { return items[i] }, selected, height, style)
}

func (u *UI) list(id string, count int, item func(int) ListItem, selected *int, height float32, style []ListStyle) bool {
	id = u.widgetID(id)
	o := styled(u.styles().List, style)
	s := o.resolve(u.Theme)
	auto := height == AutoHeight
	if auto {
		height = float32(count) * s.RowHeight
	}
	b := u.next(max(0, height))
	events := u.listSurface(id, b, o.FocusIndicator)
	v := u.beginRows(id, b, count, s.RowHeight)
	v.bar.Hidden = v.bar.Hidden || o.HideScrollbar
	if auto {
		v.autoHeight = true
		u.clipCollection(v)
	}
	return u.rows(v, events, selected, count, s.RowHeight, func(i int) bool { return item(i).Disabled }, func(body *UI, j int, row Rect, active bool) {
		it := item(j)
		if body.semantics != nil {
			body.readerRow(id, j, it.Label, row, it.Disabled, selected)
		}
		text := body.rowBackground(b, row, j, active, it.Disabled, s)
		if s.RowSeparator.A != 0 && j+1 < count {
			body.tableRule(b, row, s.SeparatorWidth, s.RowSeparator)
		}
		box := inset(row, s.CellPadding)
		if it.Subtitle != "" {
			box.H /= 2
			sub := box
			sub.Y += box.H
			if it.Icon != nil {
				dx := min(box.H, body.Theme.FontSize) + body.Theme.Gap
				sub.X += dx
				sub.W -= dx
			}
			body.alignedLabel(sub, it.Subtitle, body.Theme.Muted, o.Align)
		}
		body.iconLabel(box, it.Icon, it.Label, LabelStyle{Text: text, Align: o.Align})
	})
}

func (u *UI) beginRows(id string, b Rect, count int, h float32) *viewport {
	v := u.beginView(id, b, nil)
	v.measure(float32(count) * h)
	return v
}

func (u *UI) rows(v *viewport, events []action, selected *int, count int, h float32, disabled func(int) bool, draw func(*UI, int, Rect, bool)) bool {
	b := v.box
	b.W = v.contentWidth()
	before := *selected
	v.selectRow(events, count, h, selected, disabled)
	// Only visit rows that intersect the viewport.
	body := *u
	body.view = v
	for j := v.firstVisibleRow(h); j < count; j++ {
		y := b.Y + float32(j)*h - v.offset
		if y >= v.clip.Y+v.clip.H {
			break
		}
		draw(&body, j, Rect{X: b.X, Y: y, W: b.W, H: h}, j == *selected)
	}
	u.scrollbar(v)
	return u.markChanged(v.id, before != *selected)
}

func (v *viewport) selectRow(events []action, count int, h float32, selected *int, disabled func(int) bool) {
	b := v.box
	if *selected < 0 || *selected >= count {
		*selected = -1
	}
	if *selected >= 0 && *selected != v.rowIndex {
		v.reveal(float32(*selected)*h, h)
	}
	for _, e := range events {
		if count == 0 {
			break
		}
		old := *selected
		switch {
		case e.click && contains(b, e.x, e.y):
			j := int((e.y - b.Y + v.offset) / h)
			if j < count {
				*selected = j
			}
		case e.key == keyUp:
			*selected = max(0, *selected-1)
		case e.key == keyDown:
			*selected = min(count-1, *selected+1)
		case e.key == keyHome:
			*selected = 0
		case e.key == keyEnd:
			*selected = count - 1
		default:
			continue
		}
		if disabled != nil && *selected >= 0 && disabled(*selected) {
			step := 1
			if e.key == keyEnd || e.key == keyUp && old >= 0 {
				step = -1
			}
			j := *selected
			*selected = old
			if e.click {
				continue
			}
			for j >= 0 && j < count && disabled(j) {
				j += step
			}
			if j >= 0 && j < count {
				*selected = j
			}
		}
		if *selected >= 0 {
			v.reveal(float32(*selected)*h, h)
		}
	}
	v.rowIndex = *selected
}

func (u *UI) rowBackground(b, row Rect, j int, selected, disabled bool, s TableStyle) Color {
	if j%2 != 0 {
		u.tablePaint(b, row, s.AlternateBackground)
	}
	if disabled {
		return u.Theme.disabledColor()
	}
	row.X += 5
	row.W -= 5
	if selected {
		u.tablePaint(b, row, s.SelectionBackground)
		if !s.HideSelectionIndicator {
			row.W = min(3, row.W)
			u.tablePaint(b, row, Solid(s.SelectionIndicator))
		}
		return s.SelectionText
	}
	if u.input.hovered(u.visible(row)) {
		u.tablePaint(b, row, s.HoverBackground)
	}
	return u.Theme.Text
}
