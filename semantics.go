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

func acceptsReaderAction(n a11y.Node, action string) bool {
	if slices.Contains(n.Actions, action) {
		return true
	}
	if n.Disabled || n.Password || n.Hidden || !slices.Contains(n.Actions, "focus") {
		return false
	}
	if raw, ok := strings.CutPrefix(action, "value:"); ok && n.Role == "slider" && n.Maximum > n.Minimum {
		v, err := strconv.ParseFloat(raw, 64)
		return err == nil && v >= n.Minimum && v <= n.Maximum
	}
	if raw, ok := strings.CutPrefix(action, "select:"); ok && (n.Role == "text" || n.Role == "textarea") {
		left, right, _ := strings.Cut(raw, ":")
		a, e1 := strconv.Atoi(left)
		z, e2 := strconv.Atoi(right)
		return e1 == nil && e2 == nil && min(a, z) >= 0 && max(a, z) <= min(len(n.Value), 4096)
	}
	return false
}

type screenReader struct {
	origin       a11y.Origin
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
			if n.ID == id && acceptsReaderAction(n, action) {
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
	applied    readerAction
	popupStart int
	nodes      []a11y.Node
	request    readerAction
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
			if q.id == n.ID && q.role == n.Role && acceptsReaderAction(n, q.action) {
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
		f.applied = q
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

func (u *UI) readerSelection(id, text string, s *selection) {
	if u.semantics == nil || u.semantics.applied.id != id {
		return
	}
	if raw, ok := strings.CutPrefix(u.semantics.applied.action, "select:"); ok {
		left, right, _ := strings.Cut(raw, ":")
		s.anchor, _ = strconv.Atoi(left)
		s.cursor, _ = strconv.Atoi(right)
		s.clamp(text)
	}
}

func (u *UI) semanticLabel(b Rect, role, text string) {
	if u.semantics != nil && text != "" {
		// This prefix cannot be produced by widgetID, including scoped IDs.
		u.semanticControl("\x00label:"+strconv.Itoa(len(u.semantics.nodes)), role, text, b)
	}
}

// Virtual children share the owner's keyboard target. Only visible children
// are visited and their actions are validated again against this frame.
func itemKey(owner, key string) string {
	return "\x00item:" + strconv.Itoa(len(owner)) + ":" + owner + key
}

func (u *UI) readerItem(owner, key, name string, box Rect, disabled, selected bool) bool {
	if u.semantics == nil {
		return false
	}
	id := itemKey(owner, key)
	q := u.semantics.request
	// Consume separately: the item itself is not a keyboard target.
	match := q.id == id && q.role == "button"
	if match {
		u.semantics.request = readerAction{}
	}
	n := u.semanticControl(id, "button", name, box)
	n.Disabled = n.Disabled || disabled
	n.Focused = selected && u.input.focus == owner
	if selected {
		n.Description = "Selected"
	}
	if !match || n.Disabled || n.Hidden || u.input.popup != nil || !u.canFocus() {
		return false
	}
	u.input.keyboardFocus = true
	u.setFocus(owner)
	u.RequestRedraw()
	return q.action == "activate"
}

func (u *UI) readerRow(owner string, index int, name string, b Rect, disabled bool, selected *int) {
	if u.readerItem(owner, strconv.Itoa(index), name, b, disabled, index == *selected) {
		*selected = index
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
	// Expose only popup items. Other overlays without semantics stay isolated.
	if s.popup != nil {
		if f.popupStart > 0 && f.popupStart <= len(nodes) {
			nodes = nodes[f.popupStart-1:]
		} else {
			nodes = nil
		}
	}
	for j := range nodes {
		n := &nodes[j]
		n.Name = accessibleText(n.Name)
		n.Description = accessibleText(n.Description)
		if n.Password {
			n.Characters = nil
			n.Value = ""
			n.Anchor, n.Cursor = 0, 0
		} else {
			n.Value = accessibleText(n.Value)
		}
		if n.Disabled || n.Role == "label" || n.Role == "status" {
			continue
		}
		n.Focused = n.Focused || s.focus == n.ID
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
	r.bridge.Update(a11y.Snapshot{Title: s.window.Title, Modal: s.modalID != "" || s.panel != nil, Nodes: nodes, Origin: r.origin})
	if more {
		r.wake.RequestRedraw()
	}
}

func readerLine(n *a11y.Node, face *textCache, text string, start int, line *shapedLine, b Rect, scale, offset float32) {
	if n == nil || n.Password || start >= 4096 || n.Hidden {
		return
	}
	add := func(a, z int, x, y float32) {
		if a+start >= 4096 {
			return
		}
		left := int32(math.Floor(float64(b.X - offset + min(x, y)/scale)))
		right := int32(math.Ceil(float64(b.X - offset + max(x, y)/scale)))
		n.Characters = append(n.Characters, a11y.Character{Start: start + a, End: start + z, X: left, Y: int32(b.Y), Width: max(1, right-left), Height: int32(b.H)})
	}
	if line != nil {
		for _, c := range line.cells {
			if c.start+start >= 4096 {
				break
			}
			add(c.start, c.end, c.from, c.to)
		}
		return
	}
	var prev rune
	var x float32
	for i, r := range text {
		if start+i >= 4096 {
			break
		}
		if prev != 0 {
			x += float32(face.face.Kern(prev, r)) / 64
		}
		advance, _ := face.face.GlyphAdvance(r)
		y := x + float32(advance)/64
		add(i, i+utf8.RuneLen(r), x, y)
		x, prev = y, r
	}
}
