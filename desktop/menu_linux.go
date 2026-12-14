package desktop

import (
	"errors"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	menuPath      = dbus.ObjectPath("/Menu")
	menuInterface = "com.canonical.dbusmenu"
)

// DBusMenu uses a synthetic root (0) and stable integer IDs. The structure
// stays fixed for the lifetime of the tray; only checkbox state changes.
type menuNode struct {
	item     MenuItem
	children []int32
}

type menu struct {
	mu      sync.Mutex
	nodes   []menuNode
	conn    *dbus.Conn
	actions chan<- func()
}

func (m *menu) add(item MenuItem, depth int) (int32, error) {
	if depth > 32 {
		return 0, errors.New("tray menu nesting exceeds 32 levels")
	}
	id := int32(len(m.nodes))
	m.nodes = append(m.nodes, menuNode{item: item})
	for _, child := range item.Submenu {
		child.Disabled = child.Disabled || item.Disabled
		key, err := m.add(child, depth+1)
		if err != nil {
			return 0, err
		}
		m.nodes[id].children = append(m.nodes[id].children, key)
	}
	return id, nil
}

func exportMenu(conn *dbus.Conn, items []MenuItem, actions chan<- func()) error {
	m := &menu{conn: conn, actions: actions}
	if _, err := m.add(MenuItem{Submenu: items}, 0); err != nil {
		return err
	}
	if err := conn.Export(m, menuPath, menuInterface); err != nil {
		return err
	}
	props, err := prop.Export(conn, menuPath, prop.Map{menuInterface: {
		"Version": {Value: uint32(4)}, "TextDirection": {Value: "ltr"},
		"Status": {Value: "normal"}, "IconThemePath": {Value: []string{}},
	}})
	if err != nil {
		return err
	}
	node := introspect.Node{Name: string(menuPath), Interfaces: []introspect.Interface{
		prop.IntrospectData, {Name: menuInterface, Methods: introspect.Methods(m), Properties: props.Introspection(menuInterface),
			Signals: []introspect.Signal{{Name: "ItemsPropertiesUpdated", Args: []introspect.Arg{{Type: "a(ia{sv})"}, {Type: "a(ias)"}}}}},
	}}
	return conn.Export(introspect.NewIntrospectable(&node), menuPath, "org.freedesktop.DBus.Introspectable")
}

type values = map[string]dbus.Variant

func (n menuNode) properties(names []string) values {
	i := n.item
	props := values{"label": dbus.MakeVariant(i.Label), "enabled": dbus.MakeVariant(!i.Disabled), "visible": dbus.MakeVariant(true)}
	switch {
	case i.Separator:
		props["type"] = dbus.MakeVariant("separator")
	case len(n.children) > 0:
		props["children-display"] = dbus.MakeVariant("submenu")
	case i.Checkable:
		props["toggle-type"] = dbus.MakeVariant("checkmark")
		props["toggle-state"] = toggleState(i.Checked)
	}
	if len(names) == 0 {
		return props
	}
	out := values{}
	for _, name := range names {
		if v, ok := props[name]; ok {
			out[name] = v
		}
	}
	return out
}

func toggleState(checked bool) dbus.Variant {
	if checked {
		return dbus.MakeVariant(int32(1))
	}
	return dbus.MakeVariant(int32(0))
}

type layout struct {
	ID         int32
	Properties values
	Children   []dbus.Variant
}

type itemProperties struct {
	ID         int32
	Properties values
}
type removedProperties struct {
	ID    int32
	Names []string
}
type menuEvent struct {
	ID        int32
	Name      string
	Data      dbus.Variant
	Timestamp uint32
}

func (m *menu) valid(id int32) bool { return id >= 0 && int(id) < len(m.nodes) }

func (m *menu) layout(id, depth int32, names []string) layout {
	n := m.nodes[id]
	l := layout{ID: id, Properties: n.properties(names)}
	if depth != 0 {
		for _, child := range n.children {
			l.Children = append(l.Children, dbus.MakeVariant(m.layout(child, depth-1, names)))
		}
	}
	return l
}

func (m *menu) GetLayout(id, depth int32, names []string) (uint32, layout, *dbus.Error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.valid(id) || depth < -1 {
		return 0, layout{}, &dbus.ErrMsgInvalidArg
	}
	return 1, m.layout(id, depth, names), nil
}

func (m *menu) GetGroupProperties(ids []int32, names []string) ([]itemProperties, *dbus.Error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(ids) == 0 {
		for id := range m.nodes {
			ids = append(ids, int32(id))
		}
	}
	var result []itemProperties
	for _, id := range ids {
		if m.valid(id) {
			result = append(result, itemProperties{id, m.nodes[id].properties(names)})
		}
	}
	return result, nil
}

func (m *menu) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.valid(id) {
		if v, ok := m.nodes[id].properties(nil)[name]; ok {
			return v, nil
		}
	}
	return dbus.Variant{}, &dbus.ErrMsgInvalidArg
}

func (m *menu) Event(id int32, name string, data dbus.Variant, timestamp uint32) *dbus.Error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.valid(id) {
		return &dbus.ErrMsgInvalidArg
	}
	n := &m.nodes[id]
	i := &n.item
	if name != "clicked" || i.Disabled || i.Separator || len(n.children) > 0 {
		return nil
	}
	action := i.Action
	if i.Checkable && i.OnToggle != nil {
		fn, next := i.OnToggle, !i.Checked
		action = func() { fn(next) }
	}
	if action != nil {
		select {
		case m.actions <- action:
		default:
			return dbus.MakeFailedError(errors.New("tray action queue full"))
		}
	}
	if i.Checkable {
		i.Checked = !i.Checked
		updated := []itemProperties{{id, values{"toggle-state": toggleState(i.Checked)}}}
		if err := m.conn.Emit(menuPath, menuInterface+".ItemsPropertiesUpdated", updated, []removedProperties{}); err != nil {
			return dbus.MakeFailedError(err)
		}
	}
	return nil
}

func (m *menu) EventGroup(events []menuEvent) ([]int32, *dbus.Error) {
	var failed []int32
	for _, e := range events {
		if m.Event(e.ID, e.Name, e.Data, e.Timestamp) != nil {
			failed = append(failed, e.ID)
		}
	}
	return failed, nil
}

func (m *menu) AboutToShow(id int32) (bool, *dbus.Error) {
	if !m.valid(id) {
		return false, &dbus.ErrMsgInvalidArg
	}
	return false, nil
}

func (m *menu) AboutToShowGroup(ids []int32) ([]int32, []int32, *dbus.Error) {
	var failed []int32
	for _, id := range ids {
		if !m.valid(id) {
			failed = append(failed, id)
		}
	}
	return nil, failed, nil
}
