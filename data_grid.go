package goi

import (
	"slices"
	"strings"
)

// GridSource supplies rows in application-defined display order. Row's ID
// is stable across sorts, Label is used for type-ahead. Index is optional.
type GridSource struct {
	Count int
	Row   func(index int) CollectionItem
	Index func(id string) int // -1 when absent
	Text  func(index int, column string) string
}

// GridColumn is application-owned. Resizing changes Width in logical units;
// reordering moves entries in the supplied slice. Keep IDs unique and stable.
type GridColumn struct {
	ID, Title                  string
	Width, MinWidth            float32
	Align                      TextAlign
	Hidden, Sortable, Editable bool
	Layout                     func(*UI, GridCell)
}

type GridCell struct {
	Row          int
	Item         CollectionItem
	Column, Text string
	Selected     bool
}

type GridOptions struct {
	Style             TableStyle
	Multi             bool
	Frozen            int // Number of leading visible columns to pin.
	SortBy            string
	Descending        bool
	Reveal, DragGroup string
	DisableTextCopy   bool // Leave row copying to the application. Cell editors still copy text.
}

// GridEdit is a proposed change. The application validates and applies it.
type GridEdit struct{ RowID, Column, Text string }

type GridResult struct {
	CollectionResult
	SortBy                                 string // Nonempty only for a new sort request.
	Descending, Resized, Reordered, Copied bool
	Edit                                   *GridEdit
}

type gridInteraction struct {
	drag         string
	start, width float32
	editing      *GridEdit
}

type gridTrack struct {
	index     int
	box, clip Rect
}

func (c GridColumn) width() float32 { return max(positive(c.MinWidth, 48), positive(c.Width, 140)) }

// DataGrid shows a fixed header above a two-axis, virtualized table.
// Apply sort and edit requests after the call, using stable row IDs.
func (u *UI) DataGrid(local string, columns []GridColumn, source GridSource, selected *Selection, height float32, options ...GridOptions) GridResult {
	o := option(options)
	style := styled(u.styles().Table, []TableStyle{o.Style}).resolve(u.Theme)
	id := u.widgetID(local)
	var result GridResult
	b := u.next(max(0, height))
	outer, header := b, b
	header.H = min(b.H, style.HeaderHeight)
	b.Y += header.H
	b.H -= header.H
	if _, ok := u.registerControl(id, b, false); !ok {
		return result
	}
	i := u.input
	if i.grids == nil {
		i.grids = map[string]*gridInteraction{}
	}
	g := i.grids[id]
	if g == nil {
		g = &gridInteraction{}
		i.grids[id] = g
	}
	hits := &collectionHits{local: local, drag: o.DragGroup}
	if !u.disabled {
		t := &u.targets[len(u.targets)-1]
		t.collection = hits
		t.keyboardFocus = style.KeyboardFocus
	}
	var tracks []gridTrack
	var width, frozen float32
	for j, col := range columns {
		if col.Hidden {
			continue
		}
		tracks = append(tracks, gridTrack{index: j, box: Rect{X: b.X + width, Y: header.Y, W: col.width(), H: header.H}})
		width += col.width()
		if len(tracks) <= o.Frozen {
			frozen = width
		}
	}
	v := u.beginView(id, b, nil)
	v.bar.Hidden = v.bar.Hidden || style.HideScrollbar
	h := style.RowHeight
	content := float32(source.Count) * h
	// Decide gutter sizes before clamping offsets. Measuring against the
	// full height first would lose the last scrollbar-width of scroll.
	available := b.W
	if v.showScrollbar(content > b.H) {
		available -= v.bar.Width
	}
	if !v.bar.Hidden && width > available && b.H >= v.bar.Width {
		v.box.H -= v.bar.Width
	}
	v.measure(content)
	b.H = v.box.H
	b.W = v.contentWidth()
	v.clip = u.visible(v.box)
	if frozen >= b.W {
		frozen = 0
	}
	x := &viewport{id: id, bar: v.bar, horizontal: true, box: Rect{X: b.X + frozen, Y: b.Y, W: b.W - frozen, H: height - header.H}}
	x.clip = u.visible(Rect{X: b.X, Y: b.Y, W: b.W, H: x.box.H})
	for _, old := range i.views {
		if old.id == id && old.xAxis != nil {
			u.restoreScroll(x, old.xAxis)
			break
		}
	}
	x.measure(width - frozen)
	v.xAxis = x
	u.tablePaint(outer, b, Solid(u.Theme.Surface))
	u.tablePaint(outer, header, paintOr(style.HeaderBackground, Solid(u.Theme.Hover)))
	for j := range tracks {
		tr := &tracks[j]
		clip := header
		clip.W = b.W
		if j >= o.Frozen || frozen == 0 {
			tr.box.X -= x.offset
			clip.X += frozen
			clip.W -= frozen
		}
		tr.clip = intersectRect(clip, tr.box)
	}
	from, to := -1, -1
	headerView := &viewport{box: header, xAxis: x, parent: u.view}
	for j, tr := range tracks {
		col := &columns[tr.index]
		key := id + "/header/" + col.ID
		hv := &viewport{box: tr.box, clip: u.visible(tr.clip), parent: u.view}
		if j >= o.Frozen || frozen == 0 {
			hv.parent = headerView
		}
		headerUI := u.child(tr.box.X, tr.box.Y, tr.box.W, tr.box.Y+tr.box.H, hv)
		if target := headerUI.gridHeader(key, tr.box, col, g, o, style, &result); target != nil {
			for _, dst := range tracks {
				if *target >= dst.clip.X && *target < dst.clip.X+dst.clip.W {
					from, to = tr.index, dst.index
					break
				}
			}
		}
	}
	r := collectionRows{source: &source}
	if !u.disabled {
		events := i.actions[id]
		result.CollectionResult = r.events(u.input, events, v, listLayout, 1, h, selected, CollectionOptions{Multi: o.Multi, Reveal: o.Reveal})
		u.markChanged(id, result.Changed)
		for _, e := range events {
			if e.key == keyCopy && !o.DisableTextCopy && i.copyText != nil && len(selected.IDs) > 0 {
				result.Copied = i.copyText(GridCopyText(columns, source, selected))
			}
			if !e.click || !e.double || e.item == "" {
				continue
			}
			row := r.index(e.item)
			if row < 0 || source.Row(row).Disabled {
				continue
			}
			for _, tr := range tracks {
				col := columns[tr.index]
				if e.x >= tr.clip.X && e.x < tr.clip.X+tr.clip.W && col.Editable {
					g.editing = &GridEdit{e.item, col.ID, source.Text(row, col.ID)}
					result.Activated = ""
				}
			}
		}
	}
	set := make(map[string]bool, len(selected.IDs))
	for _, k := range selected.IDs {
		set[k] = true
	}
	if hits.drag != "" && len(set) > 1 {
		hits.selected = source.dragSelection(set)
	}
	body := u.child(b.X, b.Y, b.W, b.Y+b.H, &viewport{box: b, clip: u.visible(b), parent: u.view})
	// Plain labels register no controls, so they can share a temporary clip.
	// Editors and custom layouts need independent viewports for input.
	var labelView viewport
	var labelUI UI
	editVisible := false
	for j := int(v.offset / h); j < source.Count; j++ {
		row := Rect{X: b.X, Y: b.Y + float32(j)*h - v.offset, W: b.W, H: h}
		if row.Y >= b.Y+b.H {
			break
		}
		if body.visible(row).H <= 0 {
			continue
		}
		it := source.Row(j)
		hits.cells = append(hits.cells, itemHit{id: it.ID, box: row, disabled: it.Disabled})
		text := body.rowBackground(outer, row, j, set[it.ID], it.Disabled, style)
		if i.focus == id && it.ID == selected.Cursor {
			body.border(row, 0, 1, u.Theme.focusColor())
		}
		for _, tr := range tracks {
			if tr.clip.W <= 0 {
				continue
			}
			col := columns[tr.index]
			cell := Rect{X: tr.box.X, Y: row.Y, W: tr.box.W, H: h}
			clip := Rect{X: tr.clip.X, Y: row.Y, W: tr.clip.W, H: h}
			value := source.Text(j, col.ID)
			if body.semantics != nil && col.Layout == nil && body.readerItem(id, itemKey(it.ID, col.ID), col.Title+": "+value, clip, it.Disabled, set[it.ID]) {
				result.Changed = result.Changed || len(selected.IDs) != 1 || !set[it.ID]
				selected.Set(it.ID)
			}
			editing := g.editing != nil && g.editing.RowID == it.ID && g.editing.Column == col.ID && col.Editable && !u.disabled && !it.Disabled
			cv, child := &labelView, &labelUI
			// Deferred labels retain the child and its clip until replay.
			if editing || col.Layout != nil || u.pending != nil {
				cv, child = &viewport{}, &UI{}
			}
			*cv = viewport{box: cell, clip: body.visible(clip), parent: v}
			*child = u.child(cell.X, cell.Y, cell.W, cell.Y+h, cv)
			child.disabled = u.disabled || it.Disabled
			if editing || col.Layout != nil {
				child.Scope(local, func(group *UI) {
					group.Scope(it.ID, func(line *UI) {
						line.Scope(col.ID, func(field *UI) {
							if editing {
								editVisible = true
								field.gridEditor(id, g, &result)
							} else {
								field.Theme.Text = text
								col.Layout(field, GridCell{j, it, col.ID, value, set[it.ID]})
							}
						})
					})
				})
			} else {
				child.iconLabel(inset(cell, style.CellPadding), nil, value, LabelStyle{Text: text, Align: col.Align, Ellipsis: true})
			}
			if style.ColumnSeparator.A != 0 {
				child.fill(Rect{X: cell.X + cell.W - style.SeparatorWidth, Y: cell.Y, W: style.SeparatorWidth, H: h}, style.ColumnSeparator)
			}
		}
		if style.RowSeparator.A != 0 {
			body.tableRule(outer, row, style.SeparatorWidth, style.RowSeparator)
		}
	}
	if !editVisible {
		g.editing = nil
	}
	u.scrollbar(v)
	u.scrollbar(x)
	u.styledFocusMark(id, b, style.FocusIndicator)
	if from >= 0 && to >= 0 && from != to {
		col := columns[from]
		if from < to {
			copy(columns[from:to], columns[from+1:to+1])
		} else {
			copy(columns[to+1:from+1], columns[to:from])
		}
		columns[to] = col
		result.Reordered = true
	}
	if result.Resized || result.Reordered || result.SortBy != "" || result.Edit != nil {
		u.RequestRedraw()
	}
	return result
}

func (source GridSource) dragSelection(set map[string]bool) []string {
	var ids []string
	// Restore display order without visiting every row for sparse selections.
	// Dense selections are cheaper to scan directly than to sort.
	if source.Index != nil && len(set) <= source.Count/8 {
		type dragRow struct {
			index int
			id    string
		}
		rows := make([]dragRow, 0, len(set))
		for id := range set {
			j := source.Index(id)
			if j >= 0 && j < source.Count {
				it := source.Row(j)
				if it.ID == id && !it.Disabled {
					rows = append(rows, dragRow{j, id})
				}
			}
		}
		slices.SortFunc(rows, func(a, b dragRow) int { return a.index - b.index })
		ids = make([]string, len(rows))
		for i, row := range rows {
			ids[i] = row.id
		}
		return ids
	}
	for j := 0; j < source.Count; j++ {
		it := source.Row(j)
		if set[it.ID] && !it.Disabled {
			ids = append(ids, it.ID)
		}
	}
	return ids
}

func (u *UI) gridHeader(key string, b Rect, col *GridColumn, g *gridInteraction, o GridOptions, s TableStyle, result *GridResult) *float32 {
	var target *float32
	title := b
	title.W = max(0, b.W-7)
	if _, ok := u.registerControl(key, title, false); !ok {
		return nil
	}
	if !u.disabled {
		for _, e := range u.input.actions[key] {
			if e.press {
				g.drag = key
				g.start = e.x
			}
			if e.release && g.drag == key {
				g.drag = ""
				if e.x-g.start > 5 || g.start-e.x > 5 {
					target = &e.x
					continue
				}
			}
			if col.Sortable && activated([]action{e}) {
				result.SortBy = col.ID
				result.Descending = o.SortBy == col.ID && !o.Descending
			}
		}
	}
	name := col.Title
	if o.SortBy == col.ID {
		if o.Descending {
			name += " ↓"
		} else {
			name += " ↑"
		}
	}
	u.iconLabel(inset(title, s.CellPadding), nil, name, LabelStyle{Text: s.HeaderText, Align: col.Align, Ellipsis: true})
	u.focusMark(key, title)
	handle := b
	handle.X += title.W
	handle.W -= title.W
	key += "/resize"
	if _, ok := u.registerControl(key, handle, false); !ok {
		return target
	}
	if !u.disabled {
		t := &u.targets[len(u.targets)-1]
		t.slider = true
		for _, e := range u.input.actions[key] {
			before := col.Width
			switch {
			case e.press:
				g.drag, g.start, g.width = key, e.x, col.Width
			case e.cancel && g.drag == key:
				col.Width = g.width
				g.drag = ""
			case e.drag && g.drag == key:
				col.Width = max(positive(col.MinWidth, 48), positive(g.width, 140)+e.x-g.start)
				if e.release {
					g.drag = ""
				}
			case e.key == keyLeft:
				col.Width = max(positive(col.MinWidth, 48), col.width()-8)
			case e.key == keyRight:
				col.Width = col.width() + 8
			}
			result.Resized = result.Resized || before != col.Width
		}
	}
	ink := u.Theme.Muted
	if u.input.focus == key || contains(u.visible(handle), u.input.x, u.input.y) {
		ink = u.Theme.Accent
	}
	u.fill(inset(handle, 2), ink)
	return target
}

func (u *UI) gridEditor(owner string, g *gridInteraction, result *GridResult) {
	key := u.widgetID("edit")
	first := u.window.lastFocus != key
	if first {
		u.Focus("edit")
	}
	n := len(u.targets)
	submit := u.TextField("edit", "", &g.editing.Text)
	if len(u.targets) > n {
		u.targets[n].numeric = true
	}
	if first {
		u.input.selection = selection{anchor: 0, cursor: len(g.editing.Text)}
	}
	cancel := false
	for _, e := range u.input.actions[key] {
		cancel = cancel || e.cancel
	}
	if submit || cancel || u.input.focus != key {
		if !cancel {
			result.Edit = g.editing
		}
		if submit || cancel {
			u.setFocus(owner)
		}
		g.editing = nil
	}
}

// GridCopyText returns visible columns as tab-separated text in source order.
func GridCopyText(columns []GridColumn, source GridSource, s *Selection) string {
	r := collectionRows{source: &source}
	var indices []int
	if source.Index != nil {
		for _, id := range s.IDs {
			if j := r.index(id); j >= 0 {
				indices = append(indices, j)
			}
		}
		slices.Sort(indices)
	} else {
		set := map[string]bool{}
		for _, id := range s.IDs {
			set[id] = true
		}
		for j := 0; j < source.Count; j++ {
			if set[source.Row(j).ID] {
				indices = append(indices, j)
			}
		}
	}
	var out strings.Builder
	clean := strings.NewReplacer("\t", " ", "\r", " ", "\n", " ")
	for n, j := range indices {
		if n > 0 {
			out.WriteByte('\n')
		}
		first := true
		for _, col := range columns {
			if col.Hidden {
				continue
			}
			if !first {
				out.WriteByte('\t')
			}
			first = false
			out.WriteString(clean.Replace(source.Text(j, col.ID)))
		}
	}
	return out.String()
}
