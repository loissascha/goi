package goi

// ListView displays a scrollable single-selection list. Use -1 for no
// selection. It returns true when the selected index changes.
func (u *UI) ListView(id string, labels []string, selected *int, height float32) bool {
	return u.rows(id, height, selected, nil, len(labels), func(row, col int) string { return labels[row] })
}

// Table displays equal-width columns with a fixed header and scrollable
// rows. Missing cells are blank. Selection works as in ListView.
func (u *UI) Table(id string, headers []string, rows [][]string, selected *int, height float32) bool {
	if len(headers) == 0 {
		return false
	}
	return u.rows(id, height, selected, headers, len(rows), func(row, col int) string {
		if col >= len(rows[row]) {
			return ""
		}
		return rows[row][col]
	})
}

func (u *UI) rows(id string, height float32, selected *int, headers []string, count int, cell func(int, int) string) bool {
	h := u.Theme.Height
	b := u.next(max(0, height))
	backgroundHover, rowHover := u.Theme.Hover, u.Theme.Surface
	if len(headers) > 0 {
		backgroundHover, rowHover = u.Theme.Surface, u.Theme.Hover
	}
	events := u.controlWithHover(id, b, false, backgroundHover)
	cols := max(1, len(headers))
	w := max(0, b.W-gutter) / float32(cols)
	column := func(j int, y float32) Rect {
		return inset(Rect{X: b.X + float32(j)*w, Y: y, W: w, H: h}, 10)
	}
	if len(headers) > 0 {
		for j, title := range headers {
			box := column(j, b.Y)
			box.H = min(h, b.H)
			u.label(box, title, u.Theme.Accent, 0)
		}
		b.Y += h
		b.H = max(0, b.H-h)
	}
	v := u.beginView(id, b, nil)
	v.measure(float32(count) * h)
	before := *selected
	v.selectRow(events, count, h, selected)
	// Only visit rows that intersect the viewport.
	body := *u
	body.view = v
	for j := int(v.offset / h); j < count; j++ {
		y := b.Y + float32(j)*h - v.offset
		if y >= b.Y+b.H {
			break
		}
		body.rowBackground(b, y, j == *selected, rowHover)
		for k := range cols {
			body.label(column(k, y), cell(j, k), u.Theme.Text, 0)
		}
	}
	u.scrollbar(v)
	return before != *selected
}

func (v *viewport) selectRow(events []action, count int, h float32, selected *int) {
	b := v.box
	if *selected < 0 || *selected >= count {
		*selected = -1
	}
	if *selected >= 0 && *selected != v.selected {
		v.reveal(float32(*selected)*h, h)
	}
	for _, e := range events {
		if count == 0 {
			break
		}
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
		if *selected >= 0 {
			v.reveal(float32(*selected)*h, h)
		}
	}
	v.selected = *selected
}

func (body *UI) rowBackground(b Rect, y float32, selected bool, hover Color) {
	h := body.Theme.Height
	row := Rect{X: b.X + 5, Y: y, W: b.W - gutter - 5, H: h}
	if selected {
		c := body.Theme.Accent
		c.A = 65
		body.fill(row, c)
		body.fill(Rect{X: row.X, Y: y, W: 3, H: h}, body.Theme.Accent)
	} else if contains(body.visible(row), body.input.x, body.input.y) {
		body.fill(row, hover)
	}
}
