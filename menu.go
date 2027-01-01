package goi

import "strconv"

// MenuStyle applies to the bar and its popup, or to an individual ContextMenu.
type MenuStyle struct {
	Background, HoverBackground                           Paint
	Text, HoverText, DisabledText, Separator, BorderColor Color
	BorderWidth, Radius, Padding, ItemHeight, MinWidth    float32
	MaxVisibleItems                                       int
}

// Only retain geometry and indices across frames. Resolve actions against
// the current frame's items so closures never outlive their UI handles.
type popup struct {
	searchable       bool
	query            string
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

func (m *popup) covers(x, y float32) bool {
	// Withhold hover until drawPopup measures a newly opened menu.
	return m.box.W == 0 || contains(m.box, x, y)
}

func (i *input) escape() {
	if i.composing() {
		i.clearComposition()
		return
	}
	if i.itemDrag != nil && i.itemDrag.active {
		i.cancelDrag()
		return
	}
	if i.popup != nil {
		i.popup = nil
		return
	}
	if i.finishRemoteSlider(true) {
		return
	}
	// Indenting editors consume Tab in both directions. Escape releases
	// editing so the next Tab can continue from this position.
	for _, t := range i.targets {
		if t.id == i.focus && t.indent {
			i.tabResume, i.focus = i.focus, ""
			i.cancelDrag()
			return
		}
	}
	if p := i.panel; p != nil {
		p.cancel = true
		i.cancelDrag()
		return
	}
	for _, t := range i.targets {
		if t.id == i.capture && (t.slider || t.documents != nil) {
			i.cancelDrag()
			return
		}
		if t.id == i.focus && t.numeric {
			i.send(t.id, action{cancel: true})
			i.focus = ""
			i.cancelDrag()
			return
		}
	}
	if i.modalID != "" {
		i.dismissEscape = true
		return
	}
	i.focus = ""
	i.cancelDrag()
}

func (i *input) contextClick(x, y float32) {
	i.keyboardFocus = false
	i.tabResume = ""
	i.lastClickID = ""
	i.x, i.y = x, y
	i.popup = nil
	for j := len(i.targets) - 1; j >= 0; j-- {
		t := i.targets[j]
		if !contains(t.box, x, y) {
			continue
		}
		i.send(t.id, action{right: true, x: x, y: y})
		if t.context {
			i.focus = t.id
			i.popup = &popup{owner: t.id, context: true, x: x, y: y, index: -1}
		}
		return
	}
}

// ContextMenu attaches an in-window right-click menu to an interactive
// widget already declared this frame. It reuses the widget's ID.
func (u *UI) ContextMenu(id string, items []MenuItem, style ...MenuStyle) {
	id = u.widgetID(id)
	if !u.valid() || u.disabled || len(items) == 0 {
		return
	}
	for j := len(u.targets) - 1; j >= 0; j-- {
		if u.targets[j].id == id {
			u.targets[j].context = true
			if m := u.input.popup; m != nil && m.context && m.owner == id {
				u.preparePopup(items, nil, styled(u.styles().Menu, style))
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
func (u *UI) MenuBar(id string, menus []MenuItem, style ...MenuStyle) {
	id = u.widgetID(id)
	if len(menus) == 0 || !u.valid() {
		return
	}
	s := styled(u.styles().Menu, style)
	b := u.nextRow(positive(s.ItemHeight, u.Theme.Height))
	u.menuShortcuts(menus)
	padding := dimension(s.Padding, 12)
	cells := make([]Rect, len(menus))
	var width float32
	for j, item := range menus {
		cells[j].W = max(1, u.typeface().width(item.Label, u.scale)+2*padding)
		width += cells[j].W
	}
	u.prefer(width)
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
	if u.semantics != nil {
		for j, item := range menus {
			if u.readerItem(id, strconv.Itoa(j), item.Label, cells[j], item.Disabled || item.Separator, false) {
				cell := cells[j]
				events = append(events, action{click: true, x: cell.X + cell.W/2, y: cell.Y + cell.H/2})
			}
		}
	}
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
			u.preparePopup(menus[m.header].Submenu, menus, s)
			active = m.header
			m.x, m.y = cells[active].X, b.Y+b.H
			m.heading = u.visible(cells[active])
		}
	}
	r := dimension(s.Radius, u.Theme.Radius)
	u.paintBox(b, paintOr(s.Background, Solid(colorOr(u.Theme.Header, u.Theme.Surface))), r)
	for j, item := range menus {
		cell := cells[j]
		c := colorOr(s.Text, u.Theme.Text)
		if item.Disabled {
			c = colorOr(s.DisabledText, u.Theme.disabledColor())
		} else if active == j || contains(u.visible(cell), i.x, i.y) {
			u.paintBox(cell, paintOr(s.HoverBackground, Solid(u.Theme.Hover)), r)
			c = colorOr(s.HoverText, u.Theme.Accent)
		}
		u.label(inset(cell, padding), item.Label, c, 0)
	}
	u.focusMark(id, b)
	u.border(b, r, dimension(s.BorderWidth, u.Theme.BorderWidth), colorOr(s.BorderColor, u.Theme.borderColor()))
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
func (u *UI) preparePopup(root, menus []MenuItem, s MenuStyle) {
	i := u.input
	m := i.popup
	items := m.level(root)
	if f := u.semantics; f != nil && f.request.action != "" && u.canFocus() {
		for j, item := range items {
			if !item.Disabled && !item.Separator && f.request.id == m.readerKey(j, item.Label) {
				m.index = j
				if f.request.action == "activate" {
					m.events = append(m.events, action{key: keyEnter})
				}
				f.request = readerAction{}
				break
			}
		}
	}
	h := positive(s.ItemHeight, u.Theme.rowHeight())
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
	u.menuTheme, u.menuStyle = u.Theme, s
}

func (m *popup) readerKey(j int, label string) string {
	key := strconv.Itoa(m.header)
	for _, i := range m.path {
		key += "/" + strconv.Itoa(i)
	}
	return itemKey(m.owner, "popup:"+key+"/"+strconv.Itoa(j)+":"+label)
}

// Popups render last, outside the declaring widget's scroll clip.
func (u *UI) drawPopup() {
	local := *u
	u = &local
	u.Theme = u.menuTheme
	s := u.menuStyle
	i := u.input
	m := i.popup
	items := u.menuItems
	h := positive(s.ItemHeight, u.Theme.rowHeight())
	s.Radius = dimension(s.Radius, u.Theme.Radius)
	pad := dimension(s.Padding, 12)
	w := positive(s.MinWidth, 160)
	for _, item := range items {
		w = max(w, u.typeface().width(item.Label+item.Shortcut.String(), u.scale)+40+2*pad)
	}
	w = min(w, u.Width)
	height := min(u.Height, h*float32(len(items)))
	if s.MaxVisibleItems > 0 {
		height = min(height, h*float32(s.MaxVisibleItems))
	}
	y := m.y
	if !m.context && y+height > u.Height && m.heading.Y > u.Height-y {
		height = min(height, m.heading.Y)
		y = m.heading.Y - height
	} else if !m.context {
		height = min(height, max(0, u.Height-y))
	}
	covered := m.covers(i.x, i.y)
	m.box = Rect{X: max(0, min(m.x, u.Width-w)), Y: max(0, min(y, u.Height-height)), W: w, H: height}
	// Earlier widgets tested hover against the previous popup bounds.
	if covered != m.covers(i.x, i.y) {
		u.RequestRedraw()
	}
	v := &viewport{box: m.box, clip: m.box, offset: max(0, m.scroll)}
	v.measure(h * float32(len(items)))
	if m.reveal && m.index >= 0 {
		v.reveal(float32(m.index)*h, h)
	}
	m.scroll = v.offset
	u.paintBox(m.box, paintOr(s.Background, Solid(colorOr(u.Theme.Overlay, u.Theme.Surface))), s.Radius)
	body := *u
	body.view = v
	if body.semantics != nil {
		body.semantics.popupStart = len(body.semantics.nodes) + 1
	}
	for j := int(m.scroll / h); j < len(items); j++ {
		item := items[j]
		row := Rect{X: m.box.X, Y: m.box.Y + float32(j)*h - m.scroll, W: w, H: h}
		if row.Y >= m.box.Y+height {
			break
		}
		if item.Separator {
			row.Y += h / 2
			row.H = 1
			body.fill(inset(row, 10), colorOr(s.Separator, colorOr(u.Theme.Divider, u.Theme.Muted)))
			continue
		}
		label := item.Label
		if body.semantics != nil {
			node := body.semanticControl(m.readerKey(j, label), "button", label, row)
			node.Disabled = node.Disabled || item.Disabled
			node.Focused = j == m.index
			node.Checked = item.Checked
		}
		if item.Checkable && item.Checked {
			label = "•  " + label
		}
		if len(item.Submenu) > 0 {
			label += "   ›"
		}
		c := colorOr(s.Text, u.Theme.Text)
		if item.Disabled {
			c = colorOr(s.DisabledText, u.Theme.disabledColor())
		} else if j == m.index || contains(body.visible(row), i.x, i.y) {
			body.paintBox(row, paintOr(s.HoverBackground, Solid(u.Theme.Hover)), s.Radius)
			c = colorOr(s.HoverText, u.Theme.Accent)
		}
		content := inset(row, pad)
		if shortcut := item.Shortcut.String(); shortcut != "" {
			body.alignedLabel(content, shortcut, c, AlignRight)
			content.W -= body.typeface().width(shortcut, body.scale) + 12
		}
		body.label(content, label, c, 0)
	}
	u.border(m.box, s.Radius, dimension(s.BorderWidth, u.Theme.BorderWidth), colorOr(s.BorderColor, u.Theme.borderColor()))
}
