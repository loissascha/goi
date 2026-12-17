package goi

// ListView displays a scrollable single-selection list. Use -1 for no
// selection. It returns true when the selected index changes.
func (u *UI) ListView(id string, labels []string, selected *int, height float32) bool {
	b := u.next(max(0, height))
	events := u.controlWithHover(id, b, false, u.Theme.Hover)
	return u.rows(id, b, events, selected, len(labels), u.Theme.Height, func(body *UI, j int, row Rect, active bool) {
		body.rowBackground(b, row.Y, active, body.Theme.Surface)
		body.label(inset(row, 10), labels[j], body.Theme.Text, 0)
	})
}

func (u *UI) rows(id string, b Rect, events []action, selected *int, count int, h float32, draw func(*UI, int, Rect, bool)) bool {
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
		draw(&body, j, Rect{X: b.X, Y: y, W: max(0, b.W-gutter), H: h}, j == *selected)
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
