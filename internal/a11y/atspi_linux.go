//go:build !android

package a11y

import (
	"slices"
	"strconv"

	"github.com/godbus/dbus/v5"
)

const (
	accessible     = "org.a11y.atspi.Accessible"
	application    = "org.a11y.atspi.Application"
	component      = "org.a11y.atspi.Component"
	action         = "org.a11y.atspi.Action"
	textInterface  = "org.a11y.atspi.Text"
	valueInterface = "org.a11y.atspi.Value"
	cache          = "org.a11y.atspi.Cache"
	cachePath      = "/org/a11y/atspi/cache"
)

func (b *bridge) lookup(m dbus.Message) (*object, *dbus.Error) {
	path := m.Headers[dbus.FieldPath].Value().(dbus.ObjectPath)
	o := b.tree.Load().objects[path]
	if o == nil {
		return nil, dbus.NewError("org.freedesktop.DBus.Error.UnknownObject", nil)
	}
	return o, nil
}

// All methods resolve the path against one immutable frame, including calls
// that race a layout change or the removal of the requested widget.
func query[T any](b *bridge, f func(*object) T) func(dbus.Message) (T, *dbus.Error) {
	return func(m dbus.Message) (T, *dbus.Error) {
		o, err := b.lookup(m)
		if err != nil {
			var zero T
			return zero, err
		}
		return f(o), nil
	}
}

type relation struct {
	Type    uint32
	Targets []ref
}

type actionInfo struct{ Name, Description, KeyBinding string }
type rect struct{ X, Y, Width, Height int32 }

// Cache.GetItems uses the modern AT-SPI record (index and child count).
type cacheItem struct {
	Self, App, Parent ref
	Index, Count      int32
	Interfaces        []string
	Name              string
	Role              uint32
	Description       string
	States            []uint32
}

func (o *object) item(path dbus.ObjectPath) cacheItem {
	return cacheItem{ref{o.app.Bus, path}, o.app, o.parent, o.index, int32(len(o.children)),
		o.interfaces(), o.Name, o.role().number, o.Description, o.states()}
}

func (b *bridge) items() ([]cacheItem, *dbus.Error) {
	t := b.tree.Load()
	out := make([]cacheItem, 0, len(t.objects))
	out = append(out, t.objects[root].item(root), t.objects[window].item(window))
	for _, r := range t.objects[window].children {
		out = append(out, t.objects[r.Path].item(r.Path))
	}
	return out, nil
}

func (b *bridge) export(c *dbus.Conn) error {
	roleName := query(b, func(o *object) string { return o.role().name })
	empty := func(dbus.Message, int32) (string, *dbus.Error) { return "", nil }
	tables := map[string]map[string]any{
		"org.freedesktop.DBus.Properties": {"Get": b.get, "GetAll": b.getAll, "Set": b.set},
		accessible: {
			"GetApplication":   query(b, func(o *object) ref { return o.app }),
			"GetChildren":      query(b, func(o *object) []ref { return o.children }),
			"GetChildAtIndex":  b.child,
			"GetIndexInParent": query(b, func(o *object) int32 { return o.index }),
			"GetRole":          query(b, func(o *object) uint32 { return o.role().number }),
			"GetRoleName":      roleName, "GetLocalizedRoleName": roleName,
			"GetState":       query(b, (*object).states),
			"GetInterfaces":  query(b, (*object).interfaces),
			"GetRelationSet": query(b, func(*object) []relation { return nil }),
			"GetAttributes": query(b, func(o *object) map[string]string {
				a := map[string]string{}
				if o.Value != "" {
					a["value"] = o.Value
				}
				return a
			}),
		},
		component: {"GrabFocus": b.grabFocus, "GetExtents": b.extents},
		textInterface: {
			"SetCaretOffset": b.setCaret, "AddSelection": b.addSelection, "SetSelection": b.setSelection, "RemoveSelection": b.removeSelection,
			"GetCharacterExtents": b.characterExtents, "GetOffsetAtPoint": b.offsetAtPoint,
			"GetText": b.getText, "GetCharacterAtOffset": b.getCharacter,
			"GetNSelections": query(b, func(o *object) int32 { return flag(o.text() && o.Anchor != o.Cursor) }),
			"GetSelection":   b.getSelection, "GetStringAtOffset": b.stringAt,
		},
		action: {
			"GetName": b.actionName, "GetLocalizedName": b.actionName,
			"GetDescription": empty, "GetKeyBinding": empty,
			"GetActions": query(b, func(o *object) []actionInfo {
				var out []actionInfo
				for _, a := range o.Actions {
					out = append(out, actionInfo{Name: a})
				}
				return out
			}),
			"DoAction": b.doAction,
		},
	}
	for iface, methods := range tables {
		if err := c.ExportSubtreeMethodTable(methods, base, iface); err != nil {
			return err
		}
	}
	return c.ExportMethodTable(map[string]any{"GetItems": b.items}, cachePath, cache)
}

func (o *object) interfaces() []string {
	if o.Role == "application" {
		return []string{accessible, application}
	}
	out := []string{accessible, component}
	if len(o.Actions) > 0 {
		out = append(out, action)
	}
	if o.text() {
		out = append(out, textInterface)
	}
	if o.Role == "slider" && o.Maximum > o.Minimum {
		out = append(out, valueInterface)
	}
	return out
}

func (b *bridge) getAll(m dbus.Message, iface string) (map[string]dbus.Variant, *dbus.Error) {
	o, err := b.lookup(m)
	if err != nil {
		return nil, err
	}
	v := dbus.MakeVariant
	switch iface {
	case textInterface:
		if o.text() {
			return map[string]dbus.Variant{"CharacterCount": v(o.charOffset(len(o.Value))), "CaretOffset": v(o.charOffset(o.Cursor))}, nil
		}
	case valueInterface:
		if o.Role == "slider" && o.Maximum > o.Minimum {
			return map[string]dbus.Variant{"MinimumValue": v(o.Minimum), "MaximumValue": v(o.Maximum), "CurrentValue": v(o.Current), "MinimumIncrement": v(o.Step), "Text": v(o.Value)}, nil
		}
	case accessible:
		return map[string]dbus.Variant{
			"Name": v(o.Name), "Description": v(o.Description), "Parent": v(o.parent),
			"ChildCount": v(int32(len(o.children))), "Locale": v(""), "AccessibleId": v(""),
		}, nil
	case application:
		if o.Role == "application" {
			return map[string]dbus.Variant{
				"ToolkitName": v("Goi"), "Version": v(""), "AtspiVersion": v("2.1"), "Id": v(b.appID.Load()),
			}, nil
		}
	case action:
		return map[string]dbus.Variant{"NActions": v(int32(len(o.Actions)))}, nil
	}
	return nil, dbus.NewError("org.freedesktop.DBus.Error.UnknownInterface", nil)
}

func (b *bridge) get(m dbus.Message, iface, key string) (dbus.Variant, *dbus.Error) {
	props, err := b.getAll(m, iface)
	if err != nil {
		return dbus.Variant{}, err
	}
	v, ok := props[key]
	if !ok {
		return v, dbus.NewError("org.freedesktop.DBus.Error.UnknownProperty", nil)
	}
	return v, nil
}

func (b *bridge) set(m dbus.Message, iface, key string, v dbus.Variant) *dbus.Error {
	if iface == valueInterface && key == "CurrentValue" {
		o, err := b.lookup(m)
		if err != nil {
			return err
		}
		value, ok := v.Value().(float64)
		if ok && !o.Disabled && o.Role == "slider" && o.Maximum > o.Minimum && value >= o.Minimum && value <= o.Maximum && b.request != nil && b.request(o.ID, "value:"+strconv.FormatFloat(value, 'g', -1, 64)) {
			return nil
		}
		return &dbus.ErrMsgInvalidArg
	}
	id, ok := v.Value().(int32)
	if m.Headers[dbus.FieldPath].Value() == dbus.ObjectPath(root) && iface == application && key == "Id" && ok {
		b.appID.Store(id)
		return nil
	}
	return &dbus.ErrMsgInvalidArg
}

func (b *bridge) child(m dbus.Message, i int32) (ref, *dbus.Error) {
	o, err := b.lookup(m)
	if err != nil {
		return ref{}, err
	}
	if i < 0 || int(i) >= len(o.children) {
		return ref{"", "/org/a11y/atspi/null"}, nil
	}
	return o.children[i], nil
}

func (b *bridge) extents(m dbus.Message, coords uint32) (rect, *dbus.Error) {
	o, err := b.lookup(m)
	if err != nil {
		return rect{}, err
	}
	return o.convert(rect{o.X, o.Y, o.Width, o.Height}, coords)
}

func (o *object) convert(r rect, coords uint32) (rect, *dbus.Error) {
	if coords == 0 && o.origin.Scale > 0 {
		scale := func(v int32) int32 { return int32(float32(v) * o.origin.Scale) }
		return rect{o.origin.X + scale(r.X), o.origin.Y + scale(r.Y), scale(r.Width), scale(r.Height)}, nil
	}
	// Window and parent coordinates coincide in this flat hierarchy.
	if coords != 1 && coords != 2 {
		return rect{}, dbus.NewError("org.freedesktop.DBus.Error.NotSupported", nil)
	}
	return r, nil
}

func (b *bridge) actionName(m dbus.Message, i int32) (string, *dbus.Error) {
	o, err := b.lookup(m)
	if err != nil {
		return "", err
	}
	if i < 0 || int(i) >= len(o.Actions) {
		return "", &dbus.ErrMsgInvalidArg
	}
	return o.Actions[i], nil
}

func (b *bridge) perform(o *object, a string) bool {
	return !o.Disabled && b.ctx.Err() == nil && b.request != nil && slices.Contains(o.Actions, a) && b.request(o.ID, a)
}

func (b *bridge) grabFocus(m dbus.Message) (bool, *dbus.Error) {
	o, err := b.lookup(m)
	return err == nil && b.perform(o, "focus"), err
}

func (b *bridge) doAction(m dbus.Message, i int32) (bool, *dbus.Error) {
	o, err := b.lookup(m)
	return err == nil && i >= 0 && int(i) < len(o.Actions) && b.perform(o, o.Actions[i]), err
}
