package goi

import "slices"

// DocumentTab.ID stays fixed across renames and reordering.
type DocumentTab struct {
	ID, Label                string
	Icon                     *Icon
	Dirty, Disabled, NoClose bool
}

type DocumentTabsOptions struct {
	Style     TabsStyle
	MinWidth  float32
	Shortcuts bool // Ctrl+Tab, Ctrl+Shift+Tab and Ctrl/Cmd+W for one strip per window.
}

type DocumentTabsResult struct {
	Changed, Reordered bool
	Close              string // Request only. Remove this ID after checking unsaved changes.
}

// Keep the last drawn IDs and geometry, never application documents or icons.
type documentStrip struct {
	shortcuts       bool
	first           int
	active, pressed string
	closing         bool
	cells           []documentCell
	prev, next      Rect
}

type documentCell struct {
	id         string
	box, close Rect
}

func (s *windowState) documentCycle() string {
	if s.mods&^ModShift != ModCtrl || s.popup != nil || s.panel != nil {
		return ""
	}
	for _, t := range s.targets {
		if t.documents != nil && t.documents.shortcuts {
			return t.id
		}
	}
	return ""
}

func (s *documentStrip) hit(x, y float32) (string, bool) {
	for _, cell := range s.cells {
		if contains(cell.box, x, y) {
			return cell.id, contains(cell.close, x, y)
		}
	}
	return "", false
}

func moveDocument(tabs []DocumentTab, from, to int) {
	tab := tabs[from]
	if from < to {
		copy(tabs[from:to], tabs[from+1:to+1])
	} else {
		copy(tabs[to+1:from+1], tabs[to:from])
	}
	tabs[to] = tab
}

// DocumentTabs draws a single focus stop. Dragging reorders tabs in place;
// closing always requires the caller to remove the document.
func (u *UI) DocumentTabs(id string, tabs []DocumentTab, active *string, options ...DocumentTabsOptions) DocumentTabsResult {
	return u.documentTabs(id, tabs, active, option(options), nil)
}

func (u *UI) documentTabs(id string, tabs []DocumentTab, active *string, o DocumentTabsOptions, drop func(string, float32, float32)) DocumentTabsResult {
	var result DocumentTabsResult
	before := *active
	n := len(tabs)
	if n == 0 {
		*active = ""
		result.Changed = before != ""
		return result
	}
	key := u.widgetID(id)
	style := styled(u.styles().Tabs, []TabsStyle{o.Style})
	box := u.nextRow(positive(style.Height, u.Theme.Height))
	if _, ok := u.registerControl(key, box, false); !ok {
		return result
	}
	var strip *documentStrip
	for _, t := range u.input.targets {
		if t.id == key {
			strip = t.documents
			break
		}
	}
	if strip == nil {
		strip = &documentStrip{}
	}
	strip.shortcuts = o.Shortcuts
	if !u.disabled {
		u.targets[len(u.targets)-1].documents = strip
	}
	index := func(id string) int { return slices.IndexFunc(tabs, func(t DocumentTab) bool { return t.ID == id }) }
	find := func(start, delta int) int {
		for range n {
			start = (start + n) % n
			if !tabs[start].Disabled {
				return start
			}
			start += delta
		}
		return -1
	}
	current := index(before)
	if current < 0 || tabs[current].Disabled {
		current = find(0, 1)
	}
	area := box
	nav := float32(0)
	minWidth := positive(o.MinWidth, 132)
	if u.preferred != nil {
		widest := minWidth
		for _, tab := range tabs {
			w := u.iconTextWidth(tab.Icon, tab.Label, box.H, 0, 0) + 2*dimension(style.Padding, 8)
			if tab.Dirty {
				w += 14
			}
			if !tab.NoClose && !tab.Disabled {
				w += 32
			}
			widest = max(widest, w)
		}
		u.prefer(float32(n) * widest)
	}
	if box.W < float32(n)*minWidth {
		nav = min(box.H, box.W/4)
		area.X += nav
		area.W -= 2 * nav
	}
	count := min(n, max(1, int(area.W/minWidth)))
	reveal := strip.active != before || len(strip.cells) != count || current >= 0 && tabs[current].ID != before
	closeTab := func(j int) {
		if j >= 0 && !tabs[j].Disabled && !tabs[j].NoClose {
			result.Close = tabs[j].ID
		}
	}
	for _, e := range u.input.actions[key] {
		switch {
		case e.cancel:
			strip.pressed = ""
		case e.press:
			strip.pressed, strip.closing = strip.hit(e.x, e.y)
		case e.release:
			from := index(strip.pressed)
			strip.pressed = ""
			if !e.click {
				if drop != nil && from >= 0 && !strip.closing && !tabs[from].Disabled && !contains(box, e.x, e.y) {
					drop(tabs[from].ID, e.x, e.y)
				}
				continue
			}
			if from < 0 {
				if contains(strip.prev, e.x, e.y) {
					strip.first--
				}
				if contains(strip.next, e.x, e.y) {
					strip.first++
				}
				continue
			}
			if tabs[from].Disabled {
				continue
			}
			dst, closing := strip.hit(e.x, e.y)
			to := index(dst)
			if strip.closing {
				if closing && to == from {
					closeTab(from)
				}
				continue
			}
			if to < 0 {
				continue
			}
			if from != to {
				moveDocument(tabs, from, to)
				result.Reordered = true
			}
			current, reveal = to, true
		case e.key == keyRight || e.key == keyLeft:
			delta := 1
			if e.key == keyLeft {
				delta = -1
			}
			if current >= 0 && e.mods&^ModShift == 0 && (e.shift || e.mods.Shift()) {
				to := current + delta
				if to >= 0 && to < n {
					moveDocument(tabs, current, to)
					current, result.Reordered = to, true
				}
			} else {
				current = find(current+delta, delta)
			}
			reveal = true
		case e.key == keyHome:
			current, reveal = find(0, 1), true
		case e.key == keyEnd:
			current, reveal = find(n-1, -1), true
		case e.key == keyDelete:
			closeTab(current)
		}
	}
	if o.Shortcuts && u.Shortcut(ModShortcut, 'W') {
		closeTab(current)
	}
	*active = ""
	if current >= 0 {
		*active = tabs[current].ID
		if reveal {
			strip.first = min(current, max(strip.first, current-count+1))
		}
	}
	strip.active = *active
	strip.first = max(0, min(strip.first, n-count))
	result.Changed = u.markChanged(key, before != *active)
	strip.draw(u, box, area, tabs, count, current, style)
	u.focusMark(key, box)
	return result
}

func (strip *documentStrip) draw(u *UI, box, area Rect, tabs []DocumentTab, count, current int, style TabsStyle) {
	nav := area.X - box.X
	radius := dimension(style.Radius, u.Theme.Radius)
	u.paintBox(box, paintOr(style.Background, Solid(u.Theme.Surface)), radius)
	strip.prev = Rect{X: box.X, Y: box.Y, W: nav, H: box.H}
	strip.next = Rect{X: area.X + area.W, Y: box.Y, W: nav, H: box.H}
	if nav > 0 {
		if strip.first > 0 {
			u.alignedLabel(strip.prev, "‹", u.Theme.Text, AlignCenter)
		}
		if strip.first+count < len(tabs) {
			u.alignedLabel(strip.next, "›", u.Theme.Text, AlignCenter)
		}
	}
	strip.cells = strip.cells[:0]
	w := area.W / float32(count)
	for j, tab := range tabs[strip.first : strip.first+count] {
		b := Rect{X: area.X + float32(j)*w, Y: area.Y, W: w, H: area.H}
		hover := contains(u.visible(b), u.input.x, u.input.y)
		c := colorOr(style.Text, u.Theme.Muted)
		if current == strip.first+j {
			u.paintBox(b, paintOr(style.SelectedBackground, Solid(u.Theme.Hover)), radius)
			c = colorOr(style.SelectedText, u.Theme.Text)
			h := min(b.H, dimension(style.IndicatorWidth, 3))
			// Keep the underline clear of the curves, even on narrow tabs.
			pad := min(radius, b.H/2, w/4)
			u.fill(Rect{X: b.X + pad, Y: b.Y + b.H - h, W: w - 2*pad, H: h}, colorOr(style.IndicatorColor, u.Theme.Accent))
		} else if hover && !tab.Disabled {
			c = colorOr(style.HoverText, u.Theme.Text)
			u.paintBox(b, style.HoverBackground, radius)
		}
		if hover && strip.pressed != "" && !strip.closing && strip.pressed != tab.ID {
			u.border(b, radius, 2, u.Theme.focusColor())
		}
		cell := documentCell{id: tab.ID, box: b}
		if !tab.NoClose && !tab.Disabled {
			cw := min(w/3, 32)
			b.W -= cw
			cell.close = Rect{X: b.X + b.W, Y: b.Y, W: cw, H: b.H}
			u.alignedLabel(cell.close, "×", c, AlignCenter)
		}
		strip.cells = append(strip.cells, cell)
		b = inset(b, min(w/8, dimension(style.Padding, 8)))
		if tab.Dirty && b.W >= 14 {
			u.rounded(Rect{X: b.X, Y: b.Y + b.H/2 - 4, W: 8, H: 8}, 4, u.Theme.Accent)
			b.X += 14
			b.W -= 14
		}
		u.iconLabel(b, tab.Icon, tab.Label, LabelStyle{Text: c, Align: style.Align, Ellipsis: true})
	}
}
