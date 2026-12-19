//go:build !android

package a11y

import (
	"slices"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"
)

type ref struct {
	Bus  string
	Path dbus.ObjectPath
}

type object struct {
	Node
	app, parent ref
	children    []ref
	index       int32
	modal       bool
}

type tree struct {
	objects map[dbus.ObjectPath]*object
	paths   map[string]dbus.ObjectPath
	serial  uint64
	focus   dbus.ObjectPath
}

func clean(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, "�"), "\x00", "�")
}

// Paths survive reordering but are never recycled for removed controls.
// Scoped widget keys are opaque bytes, not D-Bus identifiers.
func build(s Snapshot, bus string, old *tree) *tree {
	t := &tree{objects: make(map[dbus.ObjectPath]*object), paths: make(map[string]dbus.ObjectPath)}
	if old != nil {
		t.serial = old.serial
	}
	app, win := ref{bus, root}, ref{bus, window}
	title := clean(s.Title)
	t.objects[root] = &object{Node: Node{Name: title, Role: "application"}, app: app, parent: ref{registry, root}, children: []ref{win}, index: -1}
	w := &object{Node: Node{Name: title, Role: "frame"}, app: app, parent: app, modal: s.Modal}
	t.objects[window] = w
	for _, n := range s.Nodes {
		if n.Hidden {
			continue
		}
		var path dbus.ObjectPath
		if old != nil {
			path = old.paths[n.ID]
		}
		if path == "" || t.objects[path] != nil {
			t.serial++
			path = base + "/n" + dbus.ObjectPath(strconv.FormatUint(t.serial, 10))
		}
		t.paths[n.ID] = path
		n.Name, n.Description = clean(n.Name), clean(n.Description)
		if n.Password {
			n.Value = ""
		} else if n.Value != "" {
			// Snapshots supply formatted values, without numeric range or step.
			n.Value = clean(n.Value)
			if n.Description == "" {
				n.Description = n.Value
			} else if n.Description != n.Value {
				n.Description += "\n" + n.Value
			}
		}
		if n.Focused {
			t.focus = path
		}
		t.objects[path] = &object{Node: n, app: app, parent: win, index: int32(len(w.children))}
		w.children = append(w.children, ref{bus, path})
	}
	return t
}

// Wire numbers from atspi-constants.h (AtspiRole and AtspiStateType).
type role struct {
	number uint32
	name   string
}

var roles = map[string]role{
	"application": {75, "application"}, "frame": {23, "frame"},
	"button": {43, "push button"}, "checkbox": {7, "check box"},
	"radio": {44, "radio button"}, "switch": {130, "switch"},
	"text": {79, "entry"}, "textarea": {61, "text"},
	"slider": {51, "slider"}, "tabs": {38, "page tab list"},
	"label": {29, "label"}, "status": {54, "status bar"}, "custom": {39, "panel"},
}

func (o *object) role() role {
	if o.Password {
		return role{40, "password text"}
	}
	if o.modal {
		return role{16, "dialog"}
	}
	if r, ok := roles[o.Role]; ok {
		return r
	}
	return roles["custom"]
}

func (o *object) states() []uint32 {
	bits := []uint32{0, 0}
	set := func(i uint, on bool) {
		if on {
			bits[i/32] |= 1 << (i % 32)
		}
	}
	set(4, o.Checked)
	set(7, !o.ReadOnly && (o.Role == "text" || o.Role == "textarea"))
	set(8, !o.Disabled) // enabled
	set(11, slices.Contains(o.Actions, "focus"))
	set(12, o.Focused)
	set(16, o.modal)
	set(17, o.Role == "textarea")
	set(24, !o.Disabled) // sensitive
	set(25, true)        // showing
	set(26, o.Role == "text")
	set(30, true) // visible
	set(32, o.Mixed)
	set(41, o.Role == "checkbox" || o.Role == "radio" || o.Role == "switch")
	set(43, o.ReadOnly)
	return bits
}
