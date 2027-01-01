package a11y

import (
	"slices"
	"strconv"
	"strings"
	"syscall/js"
)

type browserBridge struct {
	doc, root js.Value
	request   func(string, string) bool
	click     js.Func
	last      Snapshot
	elements  map[string]js.Value
	serial    int
}

func Open(request func(string, string) bool) Bridge {
	doc := js.Global().Get("document")
	if !doc.Truthy() || !doc.Get("body").Truthy() {
		return nil
	}
	b := &browserBridge{doc: doc, request: request, root: doc.Call("createElement", "div"), elements: make(map[string]js.Value)}
	b.root.Set("id", "goi-controls")
	b.root.Get("style").Set("cssText", "position:fixed;left:0;top:0;width:1px;height:1px;overflow:hidden;clip-path:inset(50%);white-space:nowrap")
	doc.Get("body").Call("appendChild", b.root)
	b.click = js.FuncOf(func(_ js.Value, args []js.Value) any {
		target := args[0].Get("target")
		for _, n := range b.last.Nodes {
			if b.elements[n.ID].Equal(target) && len(n.Actions) > 0 {
				action := n.Actions[0]
				if canvas := doc.Call("getElementById", "goi"); canvas.Truthy() {
					canvas.Call("focus")
				}
				b.request(n.ID, action)
				break
			}
		}
		return nil
	})
	b.root.Call("addEventListener", "click", b.click)
	return b
}

func (b *browserBridge) Close() {
	b.root.Call("removeEventListener", "click", b.click)
	b.click.Release()
	b.root.Call("remove")
	if c := b.doc.Call("getElementById", "goi"); c.Truthy() {
		for _, attr := range []string{"aria-owns", "aria-activedescendant", "role", "aria-label"} {
			c.Call("removeAttribute", attr)
		}
	}
}

func sameNode(a, b Node) bool {
	if a.Minimum != b.Minimum || a.Maximum != b.Maximum || a.Current != b.Current {
		return false
	}
	return a.ID == b.ID && a.Role == b.Role && a.Name == b.Name && a.Description == b.Description && a.Value == b.Value &&
		a.Focused == b.Focused && a.Disabled == b.Disabled && a.Checked == b.Checked && a.Mixed == b.Mixed && a.ReadOnly == b.ReadOnly && a.Password == b.Password && a.Hidden == b.Hidden
}

// Keep DOM identities stable across unchanged frames and reorderings. Route
// actions back through the same validated queue as the native bridge.
func (b *browserBridge) Update(s Snapshot) {
	if b.last.Title == s.Title && b.last.Modal == s.Modal && slices.EqualFunc(b.last.Nodes, s.Nodes, sameNode) {
		return
	}
	c := b.doc.Call("getElementById", "goi")
	if !c.Truthy() {
		return
	}
	c.Call("setAttribute", "role", "application")
	c.Call("setAttribute", "aria-label", s.Title)
	c.Call("setAttribute", "aria-owns", "goi-controls")
	role := "group"
	if s.Modal {
		role = "dialog"
	}
	b.root.Call("setAttribute", "role", role)
	b.root.Call("setAttribute", "aria-label", s.Title)
	old := b.elements
	b.elements = make(map[string]js.Value, len(s.Nodes))
	active := ""
	for i, n := range s.Nodes {
		el := old[n.ID]
		delete(old, n.ID)
		if !el.Truthy() {
			el = b.doc.Call("createElement", "div")
			b.serial++
			el.Set("id", "goi-control-"+strconv.Itoa(b.serial))
		}
		b.elements[n.ID] = el
		if i >= len(b.last.Nodes) || !sameNode(n, b.last.Nodes[i]) {
			setNode(el, n)
		}
		children := b.root.Get("children")
		if i >= children.Length() {
			b.root.Call("appendChild", el)
		} else if !children.Index(i).Equal(el) {
			b.root.Call("insertBefore", el, children.Index(i))
		}
		if n.Focused {
			active = el.Get("id").String()
			if n.Role == "text" || n.Role == "textarea" {
				if editor := b.doc.Call("getElementById", "goi-input"); editor.Truthy() {
					editor.Call("setAttribute", "aria-label", n.Name)
				}
			}
		}
	}
	for _, el := range old {
		el.Call("remove")
	}
	if active != "" {
		c.Call("setAttribute", "aria-activedescendant", active)
	} else {
		c.Call("removeAttribute", "aria-activedescendant")
	}
	b.last = s
}

func setNode(el js.Value, n Node) {
	for _, key := range []string{"role", "aria-label", "aria-description", "aria-checked", "aria-readonly", "aria-valuetext", "aria-valuenow", "aria-valuemin", "aria-valuemax", "aria-multiline", "tabindex"} {
		el.Call("removeAttribute", key)
	}
	el.Set("hidden", n.Hidden)
	attr := func(k, v string) { el.Call("setAttribute", k, v) }
	if n.Name != "" {
		attr("aria-label", n.Name)
	}
	if n.Description != "" {
		attr("aria-description", n.Description)
	}
	attr("aria-disabled", strconv.FormatBool(n.Disabled))
	if len(n.Actions) > 0 {
		el.Set("tabIndex", -1)
	}
	role, value := n.Role, n.Value
	if n.Password {
		value = ""
	}
	switch role {
	case "label", "status":
		if role == "label" {
			role = "none"
		}
		value = n.Name
	case "checkbox", "radio", "switch":
		checked := strconv.FormatBool(n.Checked)
		if n.Mixed {
			checked = "mixed"
		}
		attr("aria-checked", checked)
	case "slider":
		if n.Maximum > n.Minimum {
			attr("aria-valuemin", strconv.FormatFloat(n.Minimum, 'f', -1, 32))
			attr("aria-valuemax", strconv.FormatFloat(n.Maximum, 'f', -1, 32))
		}
		attr("aria-valuetext", value)
		if val, _, _ := strings.Cut(value, " "); val != "" {
			attr("aria-valuenow", val)
		}
	case "tabs":
		role = "group"
		attr("aria-label", strings.TrimSpace(n.Name+" "+value))
	case "text", "textarea":
		attr("aria-multiline", strconv.FormatBool(role == "textarea"))
		role = "textbox"
		attr("aria-readonly", strconv.FormatBool(n.ReadOnly))
	case "custom":
		role = "group"
	}
	attr("role", role)
	if el.Get("textContent").String() != value {
		el.Set("textContent", value)
	}
}
