package goi

// Only retain geometry and indices across frames. Resolve actions against
// the current frame's items so closures never outlive their UI handles.
type popup struct {
	owner            string
	context, pressed bool
	x, y, scroll     float32
	box              Rect
	heading          Rect
	header, index    int
	reveal           bool
	path             []int
	events           []action
}

func (i *input) escape() {
	if i.popup != nil {
		i.popup = nil
		return
	}
	i.focus = ""
	i.cancelDrag()
}

func (i *input) contextClick(x, y float32) {
	i.x, i.y = x, y
	i.popup = nil
	for j := len(i.targets) - 1; j >= 0; j-- {
		t := i.targets[j]
		if !contains(t.box, x, y) {
			continue
		}
		if t.context {
			i.focus = t.id
			i.popup = &popup{owner: t.id, context: true, x: x, y: y, index: -1}
		}
		return
	}
}

// ContextMenu attaches an in-window right-click menu to an interactive
// widget already declared this frame. It reuses the widget's ID.
func (u *UI) ContextMenu(id string, items []MenuItem) {
	if !u.valid() || len(items) == 0 {
		return
	}
	for j := len(u.targets) - 1; j >= 0; j-- {
		if u.targets[j].id == id {
			u.targets[j].context = true
			if m := u.input.popup; m != nil && m.context && m.owner == id {
				u.preparePopup(items, nil)
			}
			return
		}
	}
}

func runMenuItem(item MenuItem) {
	if item.Checkable && item.OnToggle != nil {
		item.OnToggle(!item.Checked)
	}
	if item.Action != nil {
		item.Action()
	}
}

// MenuBar draws left-aligned headings sized to their labels. Give each heading a Submenu
// or an Action. Enter or Down opens the first menu when focused.
func (u *UI) MenuBar(id string, menus []MenuItem) {
	if len(menus) == 0 || !u.valid() {
		return
	}
	b := u.next(u.Theme.Height)
	padding := float32(12)
	cells := make([]Rect, len(menus))
	var width float32
	for j, item := range menus {
		cells[j].W = u.font.width(item.Label, u.scale) + 2*padding
		width += cells[j].W
	}
	// Compress only when necessary to keep every heading reachable.
	b.W = min(width, max(0, b.W))
	factor := b.W / width
	padding *= factor
	x := b.X
	for j := range cells {
		cells[j] = Rect{X: x, Y: b.Y, W: cells[j].W * factor, H: b.H}
		x += cells[j].W
	}
	if _, ok := u.registerControl(id, b, false); !ok {
		return
	}
	i := u.input
	events := i.actions[id]
	for n, e := range events {
		j := 0
		switch {
		case e.click:
			for j < len(cells) && !contains(cells[j], e.x, e.y) {
				j++
			}
			if j == len(cells) {
				continue
			}
		case e.key == keyEnter || e.key == keyDown || e.key == keySpace || e.key == keyRight:
		case e.key == keyLeft:
			j = len(menus) - 1
		default:
			continue
		}
		item := menus[j]
		if item.Disabled || item.Separator {
			continue
		}
		if len(item.Submenu) == 0 {
			runMenuItem(item)
			continue
		}
		i.popup = &popup{owner: id, header: j, index: -1, events: events[n+1:]}
		break
	}
	active := -1
	if m := i.popup; m != nil && !m.context && m.owner == id && m.header < len(menus) {
		if !menus[m.header].Disabled {
			u.preparePopup(menus[m.header].Submenu, menus)
			active = m.header
			m.x, m.y = cells[active].X, b.Y+b.H
			m.heading = u.visible(cells[active])
		}
	}
	u.rounded(b, u.Theme.Radius, u.Theme.Surface)
	for j, item := range menus {
		cell := cells[j]
		c := u.Theme.Text
		if item.Disabled {
			c = u.Theme.Muted
		} else if active == j || contains(u.visible(cell), i.x, i.y) {
			u.rounded(cell, u.Theme.Radius, u.Theme.Hover)
			c = u.Theme.Accent
		}
		u.label(inset(cell, padding), item.Label, c, 0)
	}
	u.focusMark(id, b)
}

func (m *popup) level(root []MenuItem) []MenuItem {
	items := root
	for _, j := range m.path {
		if j >= len(items) || items[j].Disabled {
			return nil
		}
		items = items[j].Submenu
	}
	if len(m.path) > 0 {
		items = append([]MenuItem{{Label: "‹  Back"}}, items...)
	}
	return items
}

func (m *popup) move(items []MenuItem, delta int) {
	if m.index < 0 && delta < 0 {
		m.index = 0
	}
	for range items {
		m.index = (m.index + delta + len(items)) % len(items)
		if !items[m.index].Disabled && !items[m.index].Separator {
			return
		}
	}
	m.index = -1
}

// Invoke actions while the declaring region is still valid.
func (u *UI) preparePopup(root, menus []MenuItem) {
	i := u.input
	m := i.popup
	items := m.level(root)
	h := u.Theme.Height
	m.reveal = false
	for _, e := range m.events {
		if len(items) == 0 {
			break
		}
		branch := m.index >= 0 && m.index < len(items) && len(items[m.index].Submenu) > 0
		if len(menus) > 0 && len(m.path) == 0 && (e.key == keyLeft || e.key == keyRight && !branch) {
			delta := 1
			if e.key == keyLeft {
				delta = -1
			}
			for range menus {
				m.header = (m.header + delta + len(menus)) % len(menus)
				if !menus[m.header].Disabled && len(menus[m.header].Submenu) > 0 {
					break
				}
			}
			root = menus[m.header].Submenu
			items = root
			m.index, m.scroll = -1, 0
			continue
		}
		switch {
		case e.key == keyDown || e.key == keyUp:
			delta := 1
			if e.key == keyUp {
				delta = -1
			}
			m.move(items, delta)
			m.reveal = true
			continue
		case e.key == keyLeft && len(m.path) > 0:
			m.index = 0
		case e.click:
			m.index = int((e.y - m.box.Y + m.scroll) / h)
		case e.key == keyRight && !branch:
			continue
		case e.key == keyEnter || e.key == keySpace || e.key == keyRight:
			if m.index < 0 {
				m.move(items, 1)
			}
		default:
			continue
		}
		if m.index < 0 || m.index >= len(items) {
			continue
		}
		item := items[m.index]
		if item.Separator || item.Disabled {
			continue
		}
		switch {
		case m.index == 0 && len(m.path) > 0:
			m.path = m.path[:len(m.path)-1]
		case len(item.Submenu) > 0:
			index := m.index
			if len(m.path) > 0 {
				index--
			}
			m.path = append(m.path, index)
		default:
			i.popup = nil
			runMenuItem(item)
			return
		}
		items = m.level(root)
		m.index, m.scroll = -1, 0
	}
	m.events = nil
	if len(items) == 0 {
		i.popup = nil
		return
	}
	u.menuItems = items
}

// Popups render last, outside the declaring widget's scroll clip.
func (u *UI) drawPopup() {
	i := u.input
	m := i.popup
	items := u.menuItems
	h := u.Theme.Height
	w := float32(160)
	for _, item := range items {
		w = max(w, u.font.width(item.Label, u.scale)+64)
	}
	w = min(w, u.Width)
	height := min(u.Height, h*float32(len(items)))
	m.box = Rect{X: max(0, min(m.x, u.Width-w)), Y: max(0, min(m.y, u.Height-height)), W: w, H: height}
	v := &viewport{box: m.box, clip: m.box, offset: max(0, m.scroll)}
	v.measure(h * float32(len(items)))
	if m.reveal && m.index >= 0 {
		v.reveal(float32(m.index)*h, h)
	}
	m.scroll = v.offset
	u.fill(m.box, u.Theme.Surface)
	body := *u
	body.view = v
	for j, item := range items {
		row := Rect{X: m.box.X, Y: m.box.Y + float32(j)*h - m.scroll, W: w, H: h}
		if item.Separator {
			row.Y += h / 2
			row.H = 1
			body.fill(inset(row, 10), u.Theme.Muted)
			continue
		}
		label := item.Label
		if item.Checkable && item.Checked {
			label = "•  " + label
		}
		if len(item.Submenu) > 0 {
			label += "   ›"
		}
		c := u.Theme.Text
		if item.Disabled {
			c = u.Theme.Muted
		} else if j == m.index || contains(body.visible(row), i.x, i.y) {
			body.fill(row, u.Theme.Hover)
			c = u.Theme.Accent
		}
		body.label(inset(row, 12), label, c, 0)
	}
}
