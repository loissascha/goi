package goi

import (
	"strings"
	"unicode/utf8"
)

type SelectMode uint8

const (
	SelectInline SelectMode = iota
	SelectPopup
)

type SelectStyle struct {
	Button ButtonStyle
	Choice ChoiceStyle
	Menu   MenuStyle
}

type SelectOptions struct {
	Style                 SelectStyle
	Mode                  SelectMode
	Searchable, Clearable bool
	MaxVisibleItems       int
	Disabled              func(index int) bool
}

// Popup selects reuse menu capture, wheel, escape and keyboard navigation.
// The query is owned by the popup and expires when the popup closes.
func (u *UI) popupSelect(id, label string, labels []string, selected *int, open *bool, o SelectOptions) bool {
	localID := id
	id = u.widgetID(id)
	i := u.input
	m := i.popup
	active := m != nil && m.owner == id && !m.context
	if active && !*open {
		i.popup = nil
		active = false
	}
	if active && m.searchable {
		events := m.events[:0]
		for _, e := range m.events {
			switch {
			case e.deletion != nil:
				end := len(m.query)
				e.deletion.apply(&m.query, &selection{anchor: end, cursor: end})
			case e.text != "":
				m.query += e.text
			case e.key == keyBackspace:
				_, n := utf8.DecodeLastRuneInString(m.query)
				m.query = m.query[:len(m.query)-n]
			case e.key == keySpace:
				continue
			default:
				events = append(events, e)
				continue
			}
			m.scroll, m.index = 0, -1
		}
		m.events = events
		label = "Search: " + m.query
	}
	n := len(u.targets)
	hit := u.buttonContent(localID, nil, label, true, o.Style.Button)
	if len(u.targets) == n {
		return false
	}
	t := &u.targets[n]
	if !active {
		for _, e := range i.actions[id] {
			if e.key == keyDown {
				hit = true
			}
		}
		if !hit {
			*open = false
			return false
		}
		m = &popup{owner: id, index: -1, searchable: o.Searchable}
		i.popup = m
		i.focus = id
	}
	t.edit = o.Searchable
	m.heading = t.box
	m.x, m.y = t.box.X, t.box.Y+t.box.H
	chosen := false
	items := make([]MenuItem, 0, len(labels)+1)
	if o.Clearable && *selected >= 0 {
		items = append(items, MenuItem{Label: "Clear", Action: func() { *selected = -1; chosen = true }})
	}
	query := strings.ToLower(m.query)
	for j, text := range labels {
		if query != "" && !strings.Contains(strings.ToLower(text), query) {
			continue
		}
		items = append(items, MenuItem{Label: text, Disabled: o.Disabled != nil && o.Disabled(j), Checkable: true, Checked: j == *selected, Action: func() { *selected = j; chosen = true }})
	}
	if len(items) == 0 {
		items = append(items, MenuItem{Label: "No results", Disabled: true})
	}
	s := styled(u.styles().Menu, []MenuStyle{o.Style.Menu})
	s.MinWidth = max(s.MinWidth, t.box.W)
	if o.MaxVisibleItems > 0 {
		s.MaxVisibleItems = o.MaxVisibleItems
	}
	u.preparePopup(items, nil, s)
	*open = i.popup == m
	t.edit = *open && o.Searchable
	return chosen
}
