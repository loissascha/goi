package goi

// TreeNode holds application-owned expansion state. IDs must be unique
// within the tree and independent of labels and positions.
type TreeNode struct {
	ID, Label string
	Expanded  bool
	Children  []TreeNode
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
func (u *UI) TreeView(id string, nodes []TreeNode, selected *string, height float32) bool {
	h := u.Theme.Height
	b := u.next(max(0, height))
	events := u.control(id, b, false)
	v := u.beginView(id, b, nil)
	before := *selected
	rows := treeRows(nodes)
	index := -1
	for j, r := range rows {
		if r.node.ID == before {
			index = j
			break
		}
	}
	v.measure(float32(len(rows)) * h)
	v.selectRow(nil, len(rows), h, &index)
	for _, e := range events {
		if e.click && (!contains(b, e.x, e.y) || e.y-b.Y+v.offset >= float32(len(rows))*h) {
			continue
		}
		v.selectRow([]action{e}, len(rows), h, &index)
		if index < 0 {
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
			} else if row.parent >= 0 {
				index = row.parent
			}
		case e.key == keyRight && branch:
			if expanded {
				index++
			} else {
				node.Expanded = true
			}
		case branch && (e.key == keyEnter || e.key == keySpace || e.click):
			node.Expanded = !expanded
		}
		if expanded != node.Expanded {
			rows = treeRows(nodes)
			v.measure(float32(len(rows)) * h)
		}
		v.selectRow(nil, len(rows), h, &index)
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
		body.rowBackground(b, y, j == index, body.Theme.Surface)
		row := rows[j]
		x := b.X + 12 + float32(row.depth)*18
		right := b.X + b.W - gutter
		if len(row.node.Children) > 0 {
			marker := "+"
			if row.node.Expanded {
				marker = "−"
			}
			body.label(Rect{X: x, Y: y, W: min(18, right-x), H: h}, marker, u.Theme.Accent, 0)
		}
		body.label(Rect{X: x + 18, Y: y, W: right - x - 18, H: h}, row.node.Label, u.Theme.Text, 0)
	}
	u.scrollbar(v)
	return before != *selected
}
