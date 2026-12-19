package goi

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/loissascha/goi/internal/a11y"
)

// AccessibleRole identifies the interaction supplied by a custom Widget.
type AccessibleRole string

const (
	RoleButton   AccessibleRole = "button"
	RoleCheckbox AccessibleRole = "checkbox"
	RoleRadio    AccessibleRole = "radio"
	RoleSwitch   AccessibleRole = "switch"
)

// Accessible supplies a name and help text for an existing control.
// Role, Value and Checked only apply to custom Widgets.
type Accessible struct {
	Name, Description string
	Role              AccessibleRole
	Value             string
	Checked           bool
}

// Describe attaches accessible information to a previously declared control
// in this scope. Call each frame. It has no effect when ScreenReader is off.
func (u *UI) Describe(id string, info Accessible) {
	if !u.valid() || u.semantics == nil {
		return
	}
	n := u.semantics.find(u.widgetID(id))
	if n == nil {
		return
	}
	if info.Name != "" {
		n.Name = info.Name
	}
	n.Description = info.Description
	if n.Role == "custom" {
		switch info.Role {
		case RoleButton, RoleCheckbox, RoleRadio, RoleSwitch:
			n.Role = string(info.Role)
		}
		n.Checked, n.Value = info.Checked, info.Value
	}
}

// Bridge callbacks may run concurrently, including while a frame is being
// built. They never hold a UI or a widget callback.
type readerAction struct{ id, role, action string }
type screenReader struct {
	bridge       a11y.Bridge
	wake         Waker
	mu           sync.Mutex
	current      []a11y.Node
	queue        []readerAction
	modal, panel string
}

func (r *screenReader) request(id, action string) bool {
	r.mu.Lock()
	if len(r.queue) < 32 {
		for _, n := range r.current {
			if n.ID == id && slices.Contains(n.Actions, action) {
				r.queue = append(r.queue, readerAction{id, n.Role, action})
				r.mu.Unlock()
				r.wake.RequestRedraw()
				return true
			}
		}
	}
	r.mu.Unlock()
	return false
}

func (r *screenReader) close() {
	r.mu.Lock()
	r.current, r.queue = nil, nil
	r.mu.Unlock()
	r.bridge.Close()
}

type semanticFrame struct {
	nodes   []a11y.Node
	request readerAction
}

func (r *screenReader) begin() *semanticFrame {
	r.mu.Lock()
	defer r.mu.Unlock()
	f := &semanticFrame{nodes: make([]a11y.Node, 0, len(r.current))}
	// Deliver one action per frame: two activations must not collapse into
	// one button result. Discard actions for controls that have disappeared.
	for len(r.queue) > 0 {
		q := r.queue[0]
		r.queue[0] = readerAction{}
		r.queue = r.queue[1:]
		for _, n := range r.current {
			if q.id == n.ID && q.role == n.Role && slices.Contains(n.Actions, q.action) {
				f.request = q
				return f
			}
		}
	}
	return f
}

func (f *semanticFrame) find(id string) *a11y.Node {
	for j := len(f.nodes) - 1; j >= 0; j-- {
		if f.nodes[j].ID == id {
			return &f.nodes[j]
		}
	}
	return nil
}

func (u *UI) semanticControl(id, role, name string, b Rect) *a11y.Node {
	f := u.semantics
	if f == nil {
		return nil
	}
	q := f.request
	if q.id == id && q.action != "" && u.canFocus() && u.input.popup == nil && b.W > 0 && b.H > 0 &&
		(q.role == role || role == "custom" && (q.action == "focus" || q.action == "activate")) {
		f.request = readerAction{}
		u.input.keyboardFocus = true
		u.focusRequest = id
		u.setFocus(id)
		// Deferred dialog changes and scroll reveal settle on the next frame.
		u.RequestRedraw()
		var k key
		switch q.action {
		case "activate":
			k = keyEnter
		case "increment":
			k = keyRight
		case "decrement":
			k = keyLeft
		}
		if k != keyNone {
			if role == "tabs" && u.Direction == RightToLeft {
				if k == keyLeft {
					k = keyRight
				} else {
					k = keyLeft
				}
			}
			u.input.send(id, action{key: k})
		}
	}
	box := intersectRect(u.visible(b), Rect{W: u.windowWidth, H: u.Height})
	n := a11y.Node{ID: id, Role: role, Name: name, Disabled: u.disabled || b.W <= 0 || b.H <= 0, Hidden: box.W <= 0 || box.H <= 0,
		X: int32(math.Floor(float64(box.X))), Y: int32(math.Floor(float64(box.Y))),
		Width: int32(math.Ceil(float64(box.W))), Height: int32(math.Ceil(float64(box.H)))}
	f.nodes = append(f.nodes, n)
	return &f.nodes[len(f.nodes)-1]
}

func (u *UI) semanticLabel(b Rect, role, text string) {
	if u.semantics != nil && text != "" {
		// This prefix cannot be produced by widgetID, including scoped IDs.
		u.semanticControl("\x00label:"+strconv.Itoa(len(u.semantics.nodes)), role, text, b)
	}
}

// Avoid keeping an entire large document alive in an asynchronous adapter.
func accessibleText(s string) string {
	const limit = 4096
	if len(s) <= limit {
		return s
	}
	n := limit
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return strings.Clone(s[:n]) + "…"
}

func (r *screenReader) publish(s *windowState, f *semanticFrame) {
	nodes := f.nodes
	// Menus have separate keyboard routing; never operate on their backdrop.
	if s.popup != nil {
		nodes = nil
	}
	for j := range nodes {
		n := &nodes[j]
		n.Name = accessibleText(n.Name)
		n.Description = accessibleText(n.Description)
		if n.Password {
			n.Value = ""
		} else {
			n.Value = accessibleText(n.Value)
		}
		if n.Disabled || n.Role == "label" || n.Role == "status" {
			continue
		}
		n.Focused = s.focus == n.ID
		switch n.Role {
		case "button", "checkbox", "radio", "switch":
			// Assistive clients commonly invoke action zero as the default.
			n.Actions = []string{"activate", "focus"}
		case "slider", "tabs":
			n.Actions = []string{"focus", "increment", "decrement"}
		default:
			n.Actions = []string{"focus"}
		}
	}
	panel := ""
	if s.panel != nil {
		panel = s.panel.owner
	}
	r.mu.Lock()
	if s.modalID != r.modal || panel != r.panel || s.popup != nil {
		// A later request must never cross an overlay boundary, even when
		// the next dialog reuses a local control ID.
		r.queue = nil
		r.modal, r.panel = s.modalID, panel
	}
	r.current = nodes
	more := len(r.queue) > 0
	r.mu.Unlock()
	r.bridge.Update(a11y.Snapshot{Title: s.window.Title, Modal: s.modalID != "" || s.panel != nil, Nodes: nodes})
	if more {
		r.wake.RequestRedraw()
	}
}
