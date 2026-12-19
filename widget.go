package goi

import (
	"fmt"
	"strconv"
)

// Scope isolates the IDs in a reusable component without adding space.
// The same key and local ID identify the same control across frames.
func (u *UI) Scope(key string, layout func(*UI)) {
	if key == "" {
		u.check(fmt.Errorf("goi: empty scope key"))
		return
	}
	u.WithTheme(u.Theme, func(body *UI) {
		// Length-prefix segments so that keys containing separators are safe.
		body.scope += scopeKey(key)
		layout(body)
	})
}

func scopeKey(key string) string { return "\x00" + strconv.Itoa(len(key)) + ":" + key }

func (u *UI) widgetID(id string) string {
	if id == "" {
		return ""
	}
	if u.scope == "" {
		if id[0] == 0 {
			return "\x00" + id
		}
		return id
	}
	return u.scope + ":" + id
}

// WidgetState describes a declared control in the current frame. Bounds and
// Visible use window coordinates. Pointer coordinates are local to Bounds.
type WidgetState struct {
	EditStarted, EditCommitted, EditCanceled bool
	ClickModifiers                           Modifiers // modifiers at the most recent activation
	Bounds, Visible                          Rect
	Pointer                                  Pointer
	Hovered, Pressed, Focused, Disabled      bool
	Clicked, DoubleClicked, RightClicked     bool
	Changed, FocusGained, FocusLost          bool
}

// State returns a snapshot, or the zero value for an undeclared ID.
func (u *UI) State(id string) WidgetState {
	if !u.valid() {
		return WidgetState{}
	}
	key := u.widgetID(id)
	enabled, exists := u.seen[key]
	if !exists {
		return WidgetState{}
	}
	list := u.targets
	if !enabled {
		list = u.inactive
	}
	for j := len(list) - 1; j >= 0; j-- {
		t := list[j]
		if t.id != key {
			continue
		}
		s := WidgetState{Bounds: t.full, Visible: t.box, Disabled: !enabled, Changed: u.changed[key]}
		flags := u.edits[key]
		s.EditStarted, s.EditCommitted, s.EditCanceled = flags&editStarted != 0, flags&editCommitted != 0, flags&editCanceled != 0
		if u.window != nil {
			s.Visible = intersectRect(Rect{W: u.windowWidth, H: u.Height}, t.box)
			s.FocusLost = u.window.lastFocus == key && u.input.focus != key
		}
		if !enabled || !u.canFocus() {
			return s
		}
		i := u.input
		s.Focused = i.focus == key
		s.FocusGained = s.Focused && (u.window == nil || u.window.lastFocus != key)
		s.Pressed = i.capture == key
		s.Hovered = contains(s.Visible, i.x, i.y) && (i.popup == nil || !contains(i.popup.box, i.x, i.y))
		for _, e := range i.actions[key] {
			if t.canvas.UseSpace && e.key == keySpace {
				continue
			}
			if e.click || e.right || !t.edit && (e.key == keyEnter || e.key == keySpace) {
				s.ClickModifiers = e.mods
			}
			s.Clicked = s.Clicked || e.click || (!t.edit && (e.key == keyEnter || e.key == keySpace))
			s.DoubleClicked = s.DoubleClicked || e.double
			s.RightClicked = s.RightClicked || e.right
		}
		s.Pointer = Pointer{X: i.x - t.full.X, Y: i.y - t.full.Y, Hovered: s.Hovered, Held: s.Pressed, Clicked: s.Clicked}
		i.populate(&s.Pointer, key)
		return s
	}
	flags := u.edits[key]
	return WidgetState{Disabled: !enabled, Changed: u.changed[key], EditStarted: flags&editStarted != 0, EditCommitted: flags&editCommitted != 0, EditCanceled: flags&editCanceled != 0}
}

const (
	editStarted uint8 = 1 << iota
	editCommitted
	editCanceled
)

func (u *UI) editEvent(id string, flags uint8) {
	if u.disabled {
		return
	}
	if u.edits == nil {
		u.edits = make(map[string]uint8)
	}
	u.edits[id] |= flags
}

func (u *UI) markChanged(id string, changed bool) bool {
	if changed && !u.disabled {
		if u.changed == nil {
			u.changed = make(map[string]bool)
		}
		u.changed[id] = true
	}
	return changed
}

func (u *UI) canFocus() bool {
	return !u.disabled && (u.input.modalID == "" || u.inModal) && (u.input.panel == nil || u.inPanel)
}

func (u *UI) setFocus(id string) {
	if u.input.focus != id {
		u.input.popup = nil
	}
	u.input.focus = id
}

// Focus requests keyboard focus this frame. May precede the target. Missing
// and disabled controls cannot take focus. Call on an event, not every frame.
func (u *UI) Focus(id string) {
	if !u.valid() || !u.canFocus() || id == "" {
		return
	}
	key := u.widgetID(id)
	u.focusRequest = key
	for _, t := range u.targets {
		if t.id == key {
			u.setFocus(key)
			return
		}
	}
}

// Focused reports whether the given local ID has keyboard focus.
func (u *UI) Focused(id string) bool {
	return u.valid() && u.canFocus() && id != "" && u.input.focus == u.widgetID(id)
}

// ClearFocus cancels any pending request and releases keyboard focus.
func (u *UI) ClearFocus() {
	if u.valid() && u.canFocus() {
		u.focusRequest = ""
		u.input.tabResume = ""
		u.setFocus("")
	}
}

// WidgetContext is borrowed for drawing only. Use UI's Draw methods or
// Renderer, and use the state returned by Widget for application logic.
type WidgetContext struct {
	WidgetState
	UI       *UI
	Renderer *Renderer
	Theme    Theme
}

// Widget reserves a focusable control without painting a default surface.
// The clipped draw may be deferred or skipped; state is always synchronous.
func (u *UI) Widget(id string, height float32, draw func(WidgetContext) error, options ...CanvasOptions) WidgetState {
	b := u.next(max(0, height))
	if u.semantics != nil {
		u.semanticControl(u.widgetID(id), "custom", "", b)
	}
	if _, ok := u.registerControl(u.widgetID(id), b, false); !ok {
		return WidgetState{}
	}
	u.configurePointer(id, option(options))
	s := u.State(id)
	if draw != nil {
		body := *u
		body.finished = true
		body.canvas(b, func(r *Renderer, _ Rect) error {
			return draw(WidgetContext{WidgetState: s, UI: &body, Renderer: r, Theme: body.Theme})
		})
	}
	return s
}
