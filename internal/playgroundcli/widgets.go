package playgroundcli

import (
	"fmt"
	"go/ast"

	"github.com/loissascha/goi"
)

func (c *compiler) controlID(e ast.Expr) string {
	id := c.text(e)
	if id == "" || c.ids[id] {
		c.fail(e, "widget IDs must be unique and nonempty")
	}
	c.ids[id] = true
	return id
}

func (c *compiler) widget(e ast.Expr) func() {
	sel, args := c.call(e)
	slot := c.receiver(sel.X)
	p := c.program
	ui := func() *goi.UI { return p.panes[slot] }
	method := sel.Sel.Name
	require := func(count int) {
		if len(args) != count {
			c.fail(e, fmt.Sprintf("%s expects %d arguments", method, count))
		}
	}
	control := func(count int) string {
		require(count)
		return c.controlID(args[0])
	}
	switch method {
	case "Label":
		require(1)
		if v := p.vars[ident(args[0])]; v != nil && v.kind == "string" {
			return func() { ui().Label(v.text) }
		}
		label := c.text(args[0])
		return func() { ui().Label(label) }
	case "Space":
		require(1)
		h := c.number(args[0])
		return func() { ui().Space(h) }
	case "Button":
		id := control(2)
		label := c.text(args[1])
		return func() { ui().Button(id, label) }
	case "Checkbox":
		id := control(3)
		label, v := c.text(args[1]), c.state(args[2], "bool")
		return func() {
			if ui().Checkbox(id, label, &v.flag) {
				ui().RequestRedraw()
			}
		}
	case "TextField":
		id := control(3)
		placeholder, v := c.text(args[1]), c.state(args[2], "string")
		return func() { ui().TextField(id, placeholder, &v.text) }
	case "Slider":
		id := control(4)
		v := c.state(args[1], "float32")
		low, high := c.number(args[2]), c.number(args[3])
		if high <= low {
			c.fail(e, "slider maximum must exceed minimum")
		}
		return func() {
			if ui().Slider(id, &v.value, low, high) {
				ui().RequestRedraw()
			}
		}
	case "Progress":
		require(1)
		if v := p.vars[ident(args[0])]; v != nil && v.kind == "float32" {
			return func() { ui().Progress(v.value) }
		}
		fraction := c.number(args[0])
		return func() { ui().Progress(fraction) }
	case "Tabs":
		id := control(3)
		list, ok := args[1].(*ast.CompositeLit)
		if !ok || len(list.Elts) == 0 || len(list.Elts) > 64 {
			c.fail(e, `expected []string{"One", "Two"} with 1–64 tabs`)
		}
		t, ok := list.Type.(*ast.ArrayType)
		if !ok || t.Len != nil || ident(t.Elt) != "string" {
			c.fail(e, "expected []string")
		}
		labels := make([]string, len(list.Elts))
		for i, elt := range list.Elts {
			labels[i] = c.text(elt)
		}
		v := c.state(args[2], "int")
		if v.page >= len(labels) {
			v.page = 0
		}
		return func() {
			if ui().Tabs(id, labels, &v.page) {
				ui().RequestRedraw()
			}
		}
	}
	c.fail(e, "unsupported widget: "+method)
	return nil
}
