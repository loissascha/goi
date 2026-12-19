package goi

import "strings"

type paletteState struct {
	id, query string
	cursor    Selection
}

// CommandPalette opens a searchable modal for enabled tools. The application
// controls opening (for example via Shortcut). On Enter or a click, run receives
// the tool ID during modal layout, after the main UI callback. Escape and outside
// clicks dismiss without running a command. Give each tool a stable, unique ID.
func (u *UI) CommandPalette(id string, open *bool, tools []Tool, run func(string)) {
	if !*open || !u.valid() {
		return
	}
	key := u.widgetID(id)
	h := 2*u.Theme.Padding + u.Theme.Height + 2*u.Theme.Gap + 6*max(u.Theme.Height, 2*u.Theme.FontSize+12) + 24
	u.Modal(id, open, ModalOptions{Width: 560, Height: h, DismissOutside: true}, func(m *UI) {
		m.Scope(id, func(body *UI) {
			i := body.input
			if i.palette == nil || i.palette.id != key {
				i.palette = &paletteState{id: key}
			}
			if chosen := body.commandList(i.palette, tools); chosen != "" {
				body.CloseModal()
				i.palette = nil
				if run != nil {
					run(chosen)
				}
			}
		})
	})
}

func (u *UI) commandList(state *paletteState, tools []Tool) string {
	before := state.query
	submit := u.TextField("search", "Search commands…", &state.query, TextFieldOptions{Clearable: true})
	items := commandMatches(tools, state.query)
	if len(items) == 0 {
		state.cursor.Set()
		u.Label("No matching commands", LabelStyle{Text: u.Theme.Muted})
		return ""
	}
	found := false
	for _, item := range items {
		if item.ID == state.cursor.Cursor {
			found = true
			break
		}
	}
	reveal := ""
	// If a command disappeared while Enter was in flight, don't
	// accidentally execute the first remaining command.
	stale := !found && state.cursor.Cursor != "" && before == state.query
	if !found || before != state.query {
		reveal = items[0].ID
		state.cursor.Set(reveal)
	}
	list := u.widgetID("results")
	for _, e := range u.input.actions[u.widgetID("search")] {
		if e.key == keyDown || e.key == keyUp {
			u.input.send(list, action{key: e.key})
		}
	}
	row := max(u.Theme.Height, 2*u.Theme.FontSize+12)
	height := max(row, u.AvailableHeight()-24-u.Theme.Gap)
	result := u.ListCollection("results", items, &state.cursor, height, CollectionOptions{Reveal: reveal, Style: ListStyle{RowHeight: row}})
	u.Label("Up / Down to select   ·   Enter to run   ·   Esc to close", LabelStyle{Text: u.Theme.Muted, Height: 24, Ellipsis: true})
	if result.Activated != "" && !stale {
		return result.Activated
	}
	for _, e := range u.input.actions[list] {
		if e.click && e.item != "" && e.item == state.cursor.Cursor {
			return e.item
		}
	}
	if submit && !stale {
		return state.cursor.Cursor
	}
	return ""
}

func commandMatches(tools []Tool, query string) []CollectionItem {
	terms := strings.Fields(strings.ToLower(query))
	var items []CollectionItem
	for _, tool := range tools {
		if tool.Disabled || tool.ID == "" {
			continue
		}
		label := tool.Label
		if label == "" {
			label = tool.ID
		}
		if len(terms) > 0 {
			text := strings.ToLower(label + " " + tool.Tooltip)
			match := true
			for _, term := range terms {
				if !strings.Contains(text, term) {
					match = false
					break
				}
			}
			if !match {
				continue
			}
		}
		hint := tool.Tooltip
		if shortcut := tool.Shortcut.String(); shortcut != "" {
			if hint != "" {
				hint = "   ·   " + hint
			}
			hint = shortcut + hint
		}
		if tool.Active {
			label = "• " + label
		}
		items = append(items, CollectionItem{ID: tool.ID, Label: label, Subtitle: hint, Icon: tool.Icon})
	}
	return items
}
