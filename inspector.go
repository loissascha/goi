package goi

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Inspector draws a diagnostic overlay and records the last inspected control.
// Set FollowFocus to inspect the keyboard focus instead of the pointer.
// The remaining fields are outputs, updated after the frame callback.
type Inspector struct {
	FollowFocus bool

	// IDs include Goi's internal scope prefixes. Empty means no control.
	ID, FocusID, HitID string
	Bounds, Visible    Rect // logical window coordinates
	Disabled, Clipped  bool
	File               string // Go source location of the application call, when available
	Line               int
	candidate          struct {
		id, file string
		line     int
	}
}

// Inspect enables a window-wide, input-transparent overlay for this frame.
// Call before laying out controls to capture their source locations.
// Keep one Inspector per window. Pass nil or omit the call to disable it.
func (u *UI) Inspect(i *Inspector) {
	if u.valid() {
		if i != nil {
			i.candidate.id = ""
		}
		u.inspector = i
	}
}

// Only unwind the stack for a potential match. Composite controls can pass
// through several Goi helpers before reaching the application call site.
func (u *UI) inspectCaller(id string, box Rect) {
	i, p := u.inspector, u.input
	// Disabled regions isolate input. Use the actual window pointer.
	if u.window != nil {
		p = &u.window.input
	}
	if i.FollowFocus && p.focus != id || !i.FollowFocus && !contains(box, p.x, p.y) {
		return
	}
	var pc [24]uintptr
	n := runtime.Callers(2, pc[:])
	frames := runtime.CallersFrames(pc[:n])
	for {
		f, more := frames.Next()
		if !strings.HasPrefix(f.Function, "github.com/loissascha/goi.") {
			i.candidate.id, i.candidate.file, i.candidate.line = id, f.File, f.Line
			return
		}
		if !more {
			return
		}
	}
}

func (u *UI) inspectTargets(i *Inspector) {
	p := u.input
	window := Rect{W: u.windowWidth, H: u.Height}
	candidate := i.candidate
	*i = Inspector{FollowFocus: i.FollowFocus}
	if u.seen[p.focus] {
		i.FocusID = p.focus
	}
	// The completed frame's active targets are installed before this hook.
	over := contains(window, p.x, p.y) && (p.popup == nil || !contains(p.popup.box, p.x, p.y))
	if over {
		i.HitID = p.hit(p.x, p.y)
	}
	id := i.HitID
	if i.FollowFocus {
		id = i.FocusID
	}
	if id != "" {
		for j := len(u.targets) - 1; j >= 0; j-- {
			if t := &u.targets[j]; t.id == id {
				i.ID, i.Bounds, i.Visible = id, t.full, intersectRect(window, t.box)
				break
			}
		}
	} else if over && !i.FollowFocus {
		// Disabled controls are inspectable, but never consume a hit. Modal
		// and panel layouts leave the background's inactive list in place.
		for j := len(u.inactive) - 1; j >= 0; j-- {
			t := &u.inactive[j]
			if p.modalID != "" && !u.modalIDs[t.id] || p.panel != nil && (t.parent == nil || t.parent.disabled) {
				continue
			}
			if contains(t.box, p.x, p.y) {
				i.ID, i.Bounds, i.Visible = t.id, t.full, intersectRect(window, t.box)
				i.Disabled = true
				break
			}
		}
	}
	// Intersecting fractional coordinates can round a width by a few ulps.
	b, v := i.Bounds, i.Visible
	i.Clipped = b.X != v.X || b.Y != v.Y || b.W-v.W > 0.001 || b.H-v.H > 0.001
	if i.ID != "" && i.ID == candidate.id {
		i.File, i.Line = candidate.file, candidate.line
	}
}

func (u *UI) drawInspector() {
	i := u.inspector
	u.inspectTargets(i)
	t := u.Theme
	mode, state, color := "Pointer", "", t.Accent
	if i.FollowFocus {
		mode = "Focus"
	}
	if i.Disabled {
		state, color = "  disabled", t.Danger
	}
	if i.Clipped {
		state += "  clipped"
	}
	if b := i.Visible; b.W > 0 && b.H > 0 {
		u.border(b, 0, min(2, b.W/2, b.H/2), color)
	}
	bounds := func(b Rect) string {
		return fmt.Sprintf("%.1f, %.1f    %.1f × %.1f", b.X, b.Y, b.W, b.H)
	}
	lines := []string{
		mode + state + "   " + strconv.Quote(i.ID),
		"Full       " + bounds(i.Bounds),
		"Visible   " + bounds(i.Visible),
		"Focus    " + strconv.Quote(i.FocusID),
		"Hit        " + strconv.Quote(i.HitID),
	}
	if i.Line > 0 {
		lines = append(lines, fmt.Sprintf("Source  %s:%d", filepath.Base(i.File), i.Line))
	}
	row := t.FontSize + 6
	box := Rect{W: min(u.windowWidth, 25*t.FontSize), H: row*float32(len(lines)) + 12}
	y := u.input.y
	if i.FollowFocus && i.Visible.H > 0 {
		y = i.Visible.Y + i.Visible.H/2
	}
	if y < u.Height/2 {
		box.Y = max(0, u.Height-box.H)
	}
	box.X = u.windowWidth - box.W
	u.fill(box, t.Background)
	u.border(box, 0, 1, color)
	line := Rect{X: box.X + 10, Y: box.Y + 6, W: box.W - 20, H: row}
	for _, s := range lines {
		u.label(line, s, t.Text, 0)
		line.Y += row
	}
}
