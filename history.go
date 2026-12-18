package goi

import (
	"time"
	"unicode/utf8"
)

type editSnapshot struct {
	text string
	sel  selection
}

// Bound both the number and total byte size of retained snapshots per field.
const historyLimit = 1 << 20

type editHistory struct {
	undo, redo []editSnapshot
	expected   string
	typed      time.Time
	cursor     int
}

func pushSnapshot(stack []editSnapshot, v editSnapshot) []editSnapshot {
	stack = append(stack, v)
	total := 0
	for j := len(stack) - 1; j >= 0; j-- {
		total += len(stack[j].text)
		if total > historyLimit || len(stack)-j > 64 {
			clear(stack[:j+1])
			return stack[j+1:]
		}
	}
	return stack
}

func (i *input) history(id string, value string, disabled bool) *editHistory {
	h := i.histories[id]
	if disabled || h != nil && h.expected != value {
		delete(i.histories, id)
		return nil
	}
	return h
}

// Called before an editing action. A handled undo/redo replaces the normal
// action, including when the corresponding stack is empty.
func (i *input) restore(id string, value *string, sel *selection, a action, disabled bool) bool {
	h := i.history(id, *value, disabled)
	if !a.undo && !a.redo {
		if h != nil && (a.text == "" || a.paste) {
			h.typed = time.Time{}
		}
		return false
	}
	if h == nil {
		return true
	}
	h.typed = time.Time{}
	from, to := &h.undo, &h.redo
	if a.redo {
		from, to = to, from
	}
	if n := len(*from); n > 0 {
		*to = pushSnapshot(*to, editSnapshot{*value, *sel})
		v := (*from)[n-1]
		(*from)[n-1] = editSnapshot{}
		*from = (*from)[:n-1]
		*value, *sel, h.expected = v.text, v.sel, v.text
	}
	return true
}

func (i *input) record(id string, before editSnapshot, value string, sel selection, a action, disabled bool) {
	if disabled || before.text == value {
		return
	}
	if len(value) > historyLimit || len(before.text) > historyLimit {
		delete(i.histories, id)
		return
	}
	h := i.histories[id]
	if h == nil {
		if i.histories == nil {
			i.histories = make(map[string]*editHistory)
		}
		h = &editHistory{}
		i.histories[id] = h
	}
	now := time.Now()
	typing := !a.paste && a.key == keyNone && utf8.RuneCountInString(a.text) == 1
	if !typing || now.Sub(h.typed) > 750*time.Millisecond || h.cursor != before.sel.cursor || before.sel.anchor != before.sel.cursor {
		h.undo = pushSnapshot(h.undo, before)
	}
	h.typed = time.Time{}
	if typing {
		h.typed = now
	}
	h.redo = nil
	h.expected, h.cursor = value, sel.cursor
}
