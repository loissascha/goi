package goi

import (
	"slices"
	"strings"
)

// ComboBoxOptions configures the popup list for ComboBox and MultiSelect.
type ComboBoxOptions struct {
	FreeText        bool // ComboBox only: accept arbitrary text on Enter or outside click.
	Clearable       bool
	MaxVisibleItems int
	RowHeight       float32
	Filter          func(CollectionItem, string) bool
}

type choiceState struct {
	query                string
	cursor               Selection
	filtering, navigated bool
}

func (o ComboBoxOptions) matches(items []CollectionItem, query string) []CollectionItem {
	if query == "" {
		return items
	}
	lower := strings.ToLower(query)
	var matches []CollectionItem
	for _, it := range items {
		match := false
		if o.Filter != nil {
			match = o.Filter(it, query)
		} else {
			match = strings.Contains(strings.ToLower(it.Label), lower)
		}
		if match {
			matches = append(matches, it)
		}
	}
	return matches
}

func (o ComboBoxOptions) size(u *UI, n int) (float32, float32) {
	count := o.MaxVisibleItems
	if count <= 0 {
		count = 6
	}
	h := positive(o.RowHeight, u.Theme.rowHeight())
	return h, h * float32(max(1, min(n, count)))
}

// ComboBox edits a label with filtered suggestions. Enter accepts the
// highlighted suggestion, Escape discards the draft. Use unique labels.
func (u *UI) ComboBox(id, placeholder string, value *string, items []CollectionItem, options ...ComboBoxOptions) bool {
	o := option(options)
	key := u.widgetID(id)
	before := *value
	state := &choiceState{query: before}
	if p := u.input.panel; p != nil && p.owner == key {
		state = p.state.(*choiceState)
	}
	parts := u.Split(Flex(1), Fixed(u.Theme.Height))
	submit := parts[0].TextField(id, placeholder, &state.query, TextFieldOptions{Clearable: o.Clearable})
	anchor := parts[0].State(id).Visible
	edited := u.changed[key]
	delete(u.changed, key)
	open := parts[1].buttonContent(id+"/open", nil, "", true)
	u.finishColumns()
	actions := u.input.actions[key]
	for _, e := range actions {
		open = open || e.click || e.key == keyDown || e.key == keyUp
	}
	if edited {
		state.filtering = true
		state.navigated = false
		state.cursor.Set()
	}
	p := u.openPanel(key, key, open || edited, state)
	if p == nil {
		return false
	}
	p.anchor = anchor
	if !p.cancel {
		matches := items
		if state.filtering {
			matches = o.matches(items, state.query)
		}
		reveal := ""
		if state.cursor.Cursor == "" {
			for _, it := range matches {
				if !it.Disabled && (state.filtering || it.Label == state.query) {
					state.cursor.Set(it.ID)
					reveal = it.ID
					break
				}
			}
		}
		row, h := o.size(u, len(matches))
		list := id + "/suggestions"
		for _, e := range actions {
			if e.key == keyDown || e.key == keyUp {
				state.navigated = true
				u.input.send(u.widgetID(list), action{key: e.key})
			}
		}
		u.layoutPanel(id, p, anchor, max(200, anchor.W+u.Theme.Height+u.Theme.Gap), h+8, 4, func(v *UI) {
			if len(matches) == 0 {
				v.Label("No matches")
				return
			}
			v.ListCollection(list, matches, &state.cursor, min(h, v.AvailableHeight()), CollectionOptions{Style: ListStyle{RowHeight: row}, Reveal: reveal})
			for _, e := range u.input.actions[v.widgetID(list)] {
				if e.key == keyEnter || e.click && e.item != "" && e.item == state.cursor.Cursor {
					submit = true
					state.navigated = true
				}
			}
		})
		if p.done || submit {
			choose := submit && (state.navigated || !o.FreeText && !(o.Clearable && state.query == ""))
			if o.FreeText || o.Clearable && state.query == "" {
				*value = state.query
			}
			for _, it := range matches {
				if !it.Disabled && (it.Label == state.query || choose && it.ID == state.cursor.Cursor) {
					*value = it.Label
					if choose && it.ID == state.cursor.Cursor {
						break
					}
				}
			}
			p.done = true
		}
	}
	if p.cancel || p.done {
		u.closePanel(p)
	}
	return u.markChanged(key, before != *value)
}

// MultiSelect edits a set of stable IDs in a searchable, checkable popup.
// Changes are live; Escape restores the selection from opening.
func (u *UI) MultiSelect(id, placeholder string, items []CollectionItem, selected *Selection, options ...ComboBoxOptions) bool {
	o := option(options)
	key := u.widgetID(id)
	var names []string
	for _, it := range items {
		if selected.Contains(it.ID) {
			names = append(names, it.Label)
		}
	}
	label := strings.Join(names, ", ")
	if label == "" {
		label = placeholder
	}
	open := u.buttonContent(id, nil, label, true, ButtonStyle{})
	anchor := u.State(id).Visible
	p := u.openPanel(key, key+"/filter", open, &choiceState{})
	if p == nil {
		return false
	}
	st := p.state.(*choiceState)
	before := slices.Clone(selected.IDs)
	if open {
		st.cursor = *selected
		st.cursor.IDs = slices.Clone(selected.IDs)
	}
	if !p.cancel {
		row, h := o.size(u, len(items))
		u.layoutPanel(id, p, anchor, max(270, anchor.W), h+2*(u.Theme.Height+u.Theme.Gap)+16, 8, func(v *UI) {
			v.TextField(id+"/filter", "Filter…", &st.query, TextFieldOptions{Clearable: true})
			matches := o.matches(items, st.query)
			if len(matches) == 0 {
				v.Label("No matches")
			} else {
				v.ListCollection(id+"/items", matches, selected, h, CollectionOptions{Multi: true, ToggleOnClick: true, Style: ListStyle{RowHeight: row},
					Layout: func(r *UI, c CollectionCell) {
						size := min(15, row, r.w)
						box := Rect{X: r.x, Y: r.y + (row-size)/2, W: size, H: size}
						r.border(box, 2, 1, c.Text)
						if c.Selected {
							r.fill(inset(box, 3), r.Theme.Accent)
						}
						label := r.next(row)
						label.X += size + r.Theme.Gap
						label.W = max(0, label.W-size-r.Theme.Gap)
						r.iconLabel(label, c.Item.Icon, c.Item.Label, LabelStyle{Text: c.Text, Ellipsis: true})
					}})
			}
			done := v
			if o.Clearable {
				buttons := v.Columns(2)
				if buttons[0].Button(id+"/clear", "Clear") {
					selected.Set()
				}
				done = buttons[1]
			}
			if done.Button(id+"/done", "Done") {
				p.done = true
			}
		})
	} else {
		*selected = st.cursor
	}
	if p.cancel || p.done {
		u.closePanel(p)
	}
	return u.markChanged(key, !slices.Equal(before, selected.IDs))
}
