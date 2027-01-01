package goi

import "fmt"

func (u *UI) clipCollection(v *viewport) {
	// A root stack has no viewport, but still scrolls with the window.
	v.clip = intersectRect(Rect{W: u.windowWidth, H: u.Height}, u.visible(v.box))
}

func (v *viewport) firstVisibleRow(h float32) int {
	return int((v.offset + max(0, v.clip.Y-v.box.Y)) / h)
}

func (u *UI) collection(local string, items []CollectionItem, s *Selection, height float32, layout collectionLayout, o CollectionOptions) CollectionResult {
	id := u.widgetID(local)
	box := u.next(max(0, height))
	r := collectionRows{items: items}
	if layout == treeLayout {
		if previous := u.input.collectionAt(id); previous != nil {
			r.tree = previous.treeBuffer
			previous.treeBuffer = nil
		}
		r.flatten()
	}
	style := styled(u.styles().List, []ListStyle{o.Style})
	grid := layout == gridLayout || layout == horizontalLayout
	if grid {
		style.RowHeight = positive(style.RowHeight, 112)
	}
	paint := style.resolve(u.Theme)
	h := paint.RowHeight
	v := u.beginView(id, box, nil)
	v.bar.Hidden = v.bar.Hidden || o.HideScrollbar || style.HideScrollbar
	v.autoHeight = height == AutoHeight
	cols := 1
	var arrowSize float32
	if layout == horizontalLayout {
		cols = max(1, r.len())
		arrowSize = u.horizontalRow(v, local, r.len(), &o)
		h = v.box.H
		paint.RowHeight = h
	} else if grid && o.AutoRowHeight {
		u.initGridHeights(v, r.len(), positive(o.MinCellWidth, 120), h)
		cols = v.grid.cols
	} else if grid {
		minWidth := positive(o.MinCellWidth, 120)
		cols = max(1, int(box.W/minWidth))
		// Probe for overflow without clamping the offset. The scrollbar
		// can remove a column and put the last rows beyond this estimate.
		if !v.autoHeight && v.showScrollbar(float32((r.len()+cols-1)/cols)*h > box.H) {
			cols = max(1, int((box.W-v.bar.Width)/minWidth))
		}
	}
	if v.grid == nil && layout != horizontalLayout {
		v.measure(float32((r.len()+cols-1)/cols) * h)
	}
	if v.autoHeight {
		box = v.box
		u.y += box.H
		u.clipCollection(v)
	}
	control := box
	if arrowSize > 0 {
		control = v.box
	}
	if _, ok := u.registerControl(id, control, false); !ok {
		u.views = u.views[:len(u.views)-1]
		return CollectionResult{}
	}
	u.rounded(box, u.Theme.Radius, u.Theme.Surface)
	targetIndex := len(u.targets) - 1
	hits := &collectionHits{local: local, grid: grid, drag: o.DragGroup, drop: o.DropGroup}
	var result CollectionResult
	if !u.disabled {
		t := &u.targets[len(u.targets)-1]
		t.collection = hits
		t.keyboardFocus = style.KeyboardFocus
		focus := u.input.focus
		result = r.events(u.input, u.input.actions[id], v, layout, cols, h, s, o)
		if u.input.focus != focus {
			u.focusRequest = u.input.focus
		}
		u.markChanged(id, result.Changed)
	}
	membership := s.Contains
	if len(s.IDs) > 1 {
		set := make(map[string]bool, len(s.IDs))
		for _, k := range s.IDs {
			set[k] = true
		}
		membership = func(k string) bool { return set[k] }
		if hits.drag != "" {
			// A filtered-out or collapsed item must never move invisibly.
			for j := 0; j < r.len(); j++ {
				it := r.at(j).item
				if set[it.ID] && !it.Disabled {
					hits.selected = append(hits.selected, it.ID)
				}
			}
		}
	}
	body := *u
	body.view = v
	if v.grid != nil {
		body.autoGrid(items, hits, s, membership, &o, paint, style.Align)
	} else {
		body.fixedCollection(r, hits, s, membership, o, paint, style.Align, layout, cols, &result)
	}
	if v.autoHeight && box.H != v.box.H {
		// Tree actions and visible row measurements can change the extent.
		u.y += v.box.H - box.H
		box = v.box
		u.clipCollection(v)
		if !u.disabled {
			t := &u.targets[targetIndex]
			t.full, t.box = box, u.visible(box)
		}
		u.RequestRedraw()
	}
	u.scrollbar(v)
	if v.xAxis != nil {
		u.scrollbar(v.xAxis)
		if o.Scroll != nil {
			previous := *o.Scroll
			o.Scroll.update(v, r.len(), o.CellWidth)
			// Earlier controls (e.g. a header toolbar) read last frame's state.
			if previous != *o.Scroll && !v.xAxis.wheelMotion.active() {
				u.RequestRedraw()
			}
		}
		if arrowSize > 0 {
			u.drawScrollArrows(v, local, arrowSize, &o)
		}
	}
	if !u.disabled {
		body.collectionIndicator(v, r, hits)
		// Retain storage only, never pointers into the application's tree.
		if layout == treeLayout && cap(r.tree) <= max(256, 4*len(r.tree)) {
			clear(r.tree)
			hits.treeBuffer = r.tree[:0]
		}
	}
	u.styledFocusMark(id, box, style.FocusIndicator)
	return result
}

func (u *UI) fixedCollection(r collectionRows, hits *collectionHits, s *Selection, membership func(string) bool, o CollectionOptions, paint TableStyle, align TextAlign, layout collectionLayout, cols int, result *CollectionResult) {
	body := u
	v := u.view
	box, id, local, grid, h := v.box, v.id, hits.local, hits.grid, paint.RowHeight
	width := v.contentWidth() / float32(cols)
	indent := positive(o.Indent, 18)
	if v.clip.W <= 0 || v.clip.H <= 0 {
		return
	}
	first, end := 0, r.len()
	if x := v.xAxis; x != nil {
		width = o.CellWidth
		box.X -= x.offset
		first = max(0, int((v.clip.X-box.X)/width))
		end = min(end, int((v.clip.X+v.clip.W-box.X)/width)+1)
		if end > first {
			hits.cells = make([]itemHit, 0, end-first)
		}
	} else {
		first = v.firstVisibleRow(h) * cols
	}
	for j := first; j < end; j++ {
		y := box.Y + float32(j/cols)*h - v.offset
		if y >= v.clip.Y+v.clip.H {
			break
		}
		b := Rect{X: box.X + float32(j%cols)*width, Y: y, W: width, H: h}
		visible := body.visible(b)
		if visible.W <= 0 || visible.H <= 0 {
			continue
		}
		row := r.at(j)
		it := row.item
		hit := itemHit{id: it.ID, box: b, disabled: it.Disabled, branch: it.Branch || len(it.Children) > 0}
		selected := membership(it.ID)
		if body.readerItem(id, it.ID, it.Label, b, it.Disabled, selected) {
			result.Changed = result.Changed || len(s.IDs) != 1 || !selected
			s.Set(it.ID)
			result.Activated = it.ID
			u.markChanged(id, result.Changed)
		}
		focused := u.input.focus == id && s.Cursor == it.ID
		hover := u.input.hovered(visible)
		text := body.collectionBackground(b, &paint, j/cols, it.Disabled, selected, focused, hover)
		content := inset(b, paint.CellPadding)
		if layout == treeLayout {
			dx := float32(row.depth) * indent
			if hit.branch {
				hit.marker = Rect{X: content.X + dx, Y: y, W: min(indent, content.W-dx), H: h}
				mark := "+"
				if it.Expanded {
					mark = "−"
				}
				body.alignedLabel(hit.marker, mark, text, AlignCenter)
			}
			content.X += dx + indent
			content.W -= dx + indent
		}
		hits.cells = append(hits.cells, hit)
		cell := CollectionCell{Item: *it, Bounds: content, Text: text, Selected: selected, Focused: focused, Hovered: hover}
		if o.Icon != nil {
			cell.Item.Icon = displayIcon(*it, o.Icon)
		}
		if o.Layout != nil {
			clip := &viewport{box: content, clip: body.visible(content), parent: v}
			if clip.clip.W > 0 && clip.clip.H > 0 {
				if it.ID == "" {
					u.check(fmt.Errorf("goi: empty scope key"))
					continue
				}
				child := body.child(content.X, content.Y, content.W, content.Y+content.H, clip)
				child.disabled = body.disabled || it.Disabled
				// The child already isolates layout and theme, as in autoGridRow.
				child.scope += scopeKey(local) + scopeKey(it.ID)
				o.Layout(&child, cell)
				child.finishColumns()
				child.finished = true
			}
		} else {
			body.drawCollectionItem(cell, grid, align)
		}
	}
}

func displayIcon(item CollectionItem, resolve func(CollectionItem) *Icon) *Icon {
	if item.Thumbnail == nil {
		if i := resolve(item); i != nil {
			return i
		}
	}
	return item.Icon
}

func (u *UI) collectionBackground(b Rect, paint *TableStyle, row int, disabled, selected, focused, hover bool) Color {
	text := u.Theme.Text
	switch {
	case disabled:
		text = u.Theme.disabledColor()
	case selected:
		u.tablePaint(u.view.box, b, paint.SelectionBackground)
		text = paint.SelectionText
		if !paint.HideSelectionIndicator {
			u.tablePaint(u.view.box, Rect{X: b.X, Y: b.Y, W: min(3, b.W), H: b.H}, Solid(paint.SelectionIndicator))
		}
	case hover:
		u.tablePaint(u.view.box, b, paint.HoverBackground)
	case row%2 == 1:
		u.tablePaint(u.view.box, b, paint.AlternateBackground)
	}
	if focused {
		u.border(b, 0, 1, u.Theme.focusColor())
	}
	if paint.RowSeparator.A != 0 {
		u.tableRule(u.view.box, b, paint.SeparatorWidth, paint.RowSeparator)
	}
	return text
}

func (u *UI) drawCollectionItem(c CollectionCell, grid bool, align TextAlign) {
	it, b := c.Item, c.Bounds
	if b.W <= 0 {
		return
	}
	if grid {
		align = AlignCenter
	}
	if it.Thumbnail != nil || it.Icon != nil {
		pic := b
		if grid {
			lines := float32(1)
			if it.Subtitle != "" {
				lines++
			}
			pic.Y += 4
			pic.H = max(0, b.H-8-lines*(u.Theme.FontSize+6))
			b.Y += pic.H + 4
			b.H -= pic.H + 4
		} else {
			pic.W = min(b.W, max(0, b.H-6))
			b.X += pic.W + u.Theme.Gap
			b.W -= pic.W + u.Theme.Gap
		}
		if it.Thumbnail != nil {
			u.paintBox(pic, ImageBackground(it.Thumbnail, ImageContain), 0)
		} else {
			u.tintIcon(it.Icon, pic, c.Text)
		}
	}
	if it.Subtitle != "" {
		b.H /= 2
		sub := b
		sub.Y += b.H
		u.iconLabel(sub, nil, it.Subtitle, LabelStyle{Text: u.Theme.Muted, Align: align, Ellipsis: true})
	}
	u.iconLabel(b, nil, it.Label, LabelStyle{Text: c.Text, Align: align, Ellipsis: true})
}
