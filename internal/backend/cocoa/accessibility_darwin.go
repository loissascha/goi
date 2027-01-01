//go:build !ios && !sdl3

package cocoa

import (
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/loissascha/goi/internal/a11y"
)

type axControl struct {
	reader *a11y.Desktop
	key    string
}

// AppKit can hold an element past the frame that removed it.
var axActions sync.Map

func axAction(obj id, cmd objc.SEL) bool {
	v, ok := axActions.Load(obj)
	if !ok {
		return false
	}
	c := v.(axControl)
	action := "activate"
	switch cmd {
	case sel("accessibilityPerformIncrement"):
		action = "increment"
	case sel("accessibilityPerformDecrement"):
		action = "decrement"
	}
	return c.reader.Request(c.key, action)
}

var axClass = sync.OnceValues(func() (id, error) {
	c, err := objc.RegisterClass("GoiAccessibleElement", objc.GetClass("NSAccessibilityElement"), nil, nil, []objc.MethodDef{
		{Cmd: sel("accessibilityPerformPress"), Fn: axAction},
		{Cmd: sel("accessibilityPerformIncrement"), Fn: axAction},
		{Cmd: sel("accessibilityPerformDecrement"), Fn: axAction},
	})
	return id(c), err
})

var axRoles = map[string]string{
	"button": "AXButton", "checkbox": "AXCheckBox", "switch": "AXCheckBox", "radio": "AXRadioButton",
	"text": "AXTextField", "textarea": "AXTextArea", "slider": "AXSlider", "tabs": "AXTabGroup",
	"label": "AXStaticText", "status": "AXStaticText",
}

func (w *Window) clearAccessibility() {
	for _, obj := range w.ax {
		axActions.Delete(obj)
		msg(obj, "release")
	}
	w.ax = nil
}

func (w *Window) Accessibility(reader *a11y.Desktop, scale, top float32) {
	cls, err := axClass()
	if err != nil {
		return
	}
	msg(w.view, "setAccessibilityElement:", false)
	children := msg(class("NSMutableArray"), "array")
	next := make(map[string]id)
	h := objc.Send[rect](w.view, sel("bounds")).H
	for _, n := range reader.Latest.Nodes {
		if n.Hidden {
			continue
		}
		obj := w.ax[n.ID]
		if obj == 0 {
			obj = msg(cls, "new")
			axActions.Store(obj, axControl{reader, n.ID})
			msg(obj, "setAccessibilityParent:", w.view)
		}
		delete(w.ax, n.ID)
		next[n.ID] = obj
		role := axRoles[n.Role]
		if role == "" {
			role = "AXGroup"
		}
		msg(obj, "setAccessibilityRole:", str(role))
		msg(obj, "setAccessibilityLabel:", str(n.Name))
		msg(obj, "setAccessibilityHelp:", str(n.Description))
		msg(obj, "setAccessibilityEnabled:", !n.Disabled)
		msg(obj, "setAccessibilityFocused:", n.Focused)
		var value id
		switch n.Role {
		case "checkbox", "radio", "switch":
			value = msg(class("NSNumber"), "numberWithBool:", n.Checked)
		case "slider":
			value = msg(class("NSNumber"), "numberWithDouble:", n.Current)
			msg(obj, "setAccessibilityMinValue:", msg(class("NSNumber"), "numberWithDouble:", n.Minimum))
			msg(obj, "setAccessibilityMaxValue:", msg(class("NSNumber"), "numberWithDouble:", n.Maximum))
		default:
			if !n.Password {
				value = str(n.Value)
			}
		}
		msg(obj, "setAccessibilityValue:", value)
		b := rect{float64(float32(n.X) * scale), h - float64(top+float32(n.Y+n.Height)*scale), float64(float32(n.Width) * scale), float64(float32(n.Height) * scale)}
		msg(obj, "setAccessibilityFrameInParentSpace:", b)
		msg(children, "addObject:", obj)
	}
	msg(w.view, "setAccessibilityChildren:", children)
	w.clearAccessibility()
	w.ax = next
}
