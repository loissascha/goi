package goi

// TreeNode holds application-owned expansion state. IDs must be unique
// within the tree and independent of labels and positions.
type TreeNode struct {
	ID, Label string
	Icon      *Icon
	Disabled  bool
	Expanded  bool
	Children  []TreeNode
}

type TreeStyle struct {
	Rows                           ListStyle
	Indent, MarkerSize             float32
	MarkerColor, GuideColor        Color
	ExpandedIcon, CollapsedIcon    *Icon
	ShowGuides, ExpandOnMarkerOnly bool
}

type treeRow struct {
	node          *TreeNode
	parent, depth int
}

func treeRows(nodes []TreeNode) []treeRow {
	var rows []treeRow
	var visit func([]TreeNode, int, int)
	visit = func(nodes []TreeNode, parent, depth int) {
		for i := range nodes {
			node := &nodes[i]
			rows = append(rows, treeRow{node, parent, depth})
			if node.Expanded {
				visit(node.Children, len(rows)-1, depth+1)
			}
		}
	}
	visit(nodes, -1, 0)
	return rows
}

// TreeView displays a scrollable hierarchy and returns true on selection
// change. Click a branch or press Enter to toggle its children.
func (u *UI) TreeView(id string, nodes []TreeNode, selected *string, height float32, style ...TreeStyle) bool {
	id = u.widgetID(id)
	o := styled(u.styles().Tree, style)
	list := styled(u.styles().List, []ListStyle{o.Rows})
	if list.Padding == 0 {
		list.Padding = 12
	}
	s := list.resolve(u.Theme)
	h := s.RowHeight
	indent, markerWidth := positive(o.Indent, 18), positive(o.MarkerSize, 18)
	b := u.next(max(0, height))
	events := u.listSurface(id, b, list.FocusIndicator)
	before := *selected
	rows := treeRows(nodes)
	v := u.beginRows(id, b, len(rows), h)
	v.bar.Hidden = v.bar.Hidden || list.HideScrollbar
	disabled := func(i int) bool { return rows[i].node.Disabled }
	markerX := func(depth int) float32 { return b.X + s.CellPadding + float32(depth)*indent }
	index := -1
	for j, r := range rows {
		if r.node.ID == before {
			index = j
			break
		}
	}
	v.selectRow(nil, len(rows), h, &index, disabled)
	for _, e := range events {
		if e.click && (!contains(b, e.x, e.y) || e.y-b.Y+v.offset >= float32(len(rows))*h) {
			continue
		}
		if e.click {
			j := int((e.y - b.Y + v.offset) / h)
			if j < 0 || j >= len(rows) || disabled(j) {
				continue
			}
		}
		v.selectRow([]action{e}, len(rows), h, &index, disabled)
		if index < 0 || disabled(index) {
			continue
		}
		row := rows[index]
		node := row.node
		branch := len(node.Children) > 0
		expanded := node.Expanded
		switch {
		case e.key == keyLeft:
			if branch && expanded {
				node.Expanded = false
			} else if row.parent >= 0 && !disabled(row.parent) {
				index = row.parent
			}
		case e.key == keyRight && branch:
			if expanded {
				for k := index + 1; k < len(rows) && rows[k].depth > row.depth; k++ {
					if rows[k].parent == index && !disabled(k) {
						index = k
						break
					}
				}
			} else {
				node.Expanded = true
			}
		case branch && (e.key == keyEnter || e.key == keySpace || e.click):
			if e.click && o.ExpandOnMarkerOnly && (e.x < markerX(row.depth) || e.x >= markerX(row.depth)+markerWidth) {
				continue
			}
			node.Expanded = !expanded
		}
		if expanded != node.Expanded {
			rows = treeRows(nodes)
			v.measure(float32(len(rows)) * h)
		}
		v.selectRow(nil, len(rows), h, &index, disabled)
	}
	if index >= 0 {
		*selected = rows[index].node.ID
	} else {
		*selected = ""
	}
	body := *u
	body.view = v
	for j := int(v.offset / h); j < len(rows); j++ {
		y := b.Y + float32(j)*h - v.offset
		if y >= b.Y+b.H {
			break
		}
		row := rows[j]
		box := Rect{X: b.X, Y: y, W: v.contentWidth(), H: h}
		if body.readerItem(id, row.node.ID, row.node.Label, box, row.node.Disabled, j == index) {
			*selected = row.node.ID
			if len(row.node.Children) > 0 {
				row.node.Expanded = !row.node.Expanded
			}
		}
		text := body.rowBackground(b, box, j, j == index, row.node.Disabled, s)
		if s.RowSeparator.A != 0 && j+1 < len(rows) {
			body.tableRule(b, box, s.SeparatorWidth, s.RowSeparator)
		}
		x := markerX(row.depth)
		right := box.X + box.W
		if o.ShowGuides {
			for k := 0; k < row.depth && markerX(k)+markerWidth/2 < right; k++ {
				body.fill(Rect{X: markerX(k) + markerWidth/2, Y: y, W: 1, H: h}, colorOr(o.GuideColor, u.Theme.Muted))
			}
		}
		if len(row.node.Children) > 0 {
			marker := "+"
			icon := o.CollapsedIcon
			if row.node.Expanded {
				marker = "−"
				icon = o.ExpandedIcon
			}
			if icon != nil {
				marker = ""
			}
			body.iconLabel(Rect{X: x, Y: y, W: min(markerWidth, right-x), H: h}, icon, marker, LabelStyle{Text: colorOr(o.MarkerColor, u.Theme.Accent), IconSize: markerWidth})
		}
		body.iconLabel(Rect{X: x + markerWidth, Y: y, W: right - x - markerWidth, H: h}, row.node.Icon, row.node.Label, LabelStyle{Text: text, Align: list.Align})
	}
	u.scrollbar(v)
	return u.markChanged(id, before != *selected)
}
