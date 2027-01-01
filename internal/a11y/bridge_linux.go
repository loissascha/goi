//go:build !android

package a11y

import (
	"context"
	"os"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	registry = "org.a11y.atspi.Registry"
	base     = "/org/a11y/atspi/accessible"
	root     = base + "/root"
	window   = base + "/window"
)

type bridge struct {
	ctx     context.Context
	cancel  context.CancelFunc
	request func(string, string) bool
	pending atomic.Pointer[Snapshot]
	wake    chan struct{}
	done    chan struct{}
	tree    atomic.Pointer[tree]
	appID   atomic.Int32
}

func Open(request func(id, action string) bool) Bridge {
	ctx, cancel := context.WithCancel(context.Background())
	b := &bridge{ctx: ctx, cancel: cancel, request: request, wake: make(chan struct{}, 1), done: make(chan struct{})}
	go b.run()
	return b
}

// Keep only the newest frame, even during bus startup or a slow signal write.
func (b *bridge) Update(s Snapshot) {
	if b.ctx.Err() == nil {
		b.pending.Store(&s)
		select {
		case b.wake <- struct{}{}:
		default:
		}
	}
}

func (b *bridge) Close() {
	b.cancel()
	select {
	case <-b.done:
	case <-time.After(100 * time.Millisecond):
	}
}

func connect(ctx context.Context) (*dbus.Conn, error) {
	addr := os.Getenv("AT_SPI_BUS_ADDRESS")
	if addr == "" {
		session, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
		if err != nil {
			return nil, err
		}
		defer session.Close()
		call, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		bus := session.Object("org.a11y.Bus", "/org/a11y/bus")
		if err := bus.CallWithContext(call, "org.a11y.Bus.GetAddress", 0).Store(&addr); err != nil {
			return nil, err
		}
	}
	return dbus.Connect(addr, dbus.WithContext(ctx))
}

func (b *bridge) run() {
	defer close(b.done)
	defer b.cancel()
	select {
	case <-b.ctx.Done():
		return
	case <-b.wake:
	}
	conn, err := connect(b.ctx)
	if err != nil {
		return
	}
	// Each window owns its bus connection. Disconnecting also unembeds it.
	defer conn.Close()
	name := conn.Names()[0]
	t := build(*b.pending.Load(), name, nil)
	b.tree.Store(t)
	if err := b.export(conn); err != nil {
		return
	}
	socket := conn.Object(registry, root)
	ctx, cancel := context.WithTimeout(b.ctx, 3*time.Second)
	err = socket.CallWithContext(ctx, "org.a11y.atspi.Socket.Embed", 0, ref{name, root}).Err
	cancel()
	if err != nil {
		return
	}
	notify(conn, nil, t)
	for {
		select {
		case <-conn.Context().Done():
			return
		case <-b.wake:
			next := build(*b.pending.Load(), name, t)
			b.tree.Store(next)
			notify(conn, t, next)
			t = next
		}
	}
}

func notify(conn *dbus.Conn, old, next *tree) {
	emit := func(path dbus.ObjectPath, event, detail string, index int32, data any) {
		conn.Emit(path, "org.a11y.atspi.Event.Object."+event, detail, index, int32(0),
			dbus.MakeVariant(data), map[string]dbus.Variant{})
	}
	if old != nil {
		if old.focus != "" && old.focus != next.focus {
			emit(old.focus, "StateChanged", "focused", 0, int32(0))
		}
		children := old.objects[window].children
		for i := len(children) - 1; i >= 0; i-- {
			r := children[i]
			if n := next.objects[r.Path]; n == nil || n.index != int32(i) {
				emit(window, "ChildrenChanged", "remove", int32(i), r)
				if n == nil {
					conn.Emit(cachePath, cache+".RemoveAccessible", r)
				}
			}
		}
		for i, r := range next.objects[window].children {
			if n := old.objects[r.Path]; n == nil || n.index != int32(i) {
				if n == nil {
					conn.Emit(cachePath, cache+".AddAccessible", next.objects[r.Path].item(r.Path))
				}
				emit(window, "ChildrenChanged", "add", int32(i), r)
			}
		}
		for path, n := range next.objects {
			if prev := old.objects[path]; prev != nil {
				if prev.Name != n.Name {
					emit(path, "PropertyChange", "accessible-name", 0, n.Name)
				}
				if prev.Description != n.Description {
					emit(path, "PropertyChange", "accessible-description", 0, n.Description)
				}
				if prev.Value != n.Value {
					emit(path, "AttributesChanged", "value", 0, n.Value)
				}
				if n.text() && prev.text() {
					if prev.Cursor != n.Cursor {
						emit(path, "TextCaretMoved", "", n.charOffset(n.Cursor), int32(0))
					}
					if (prev.Anchor != prev.Cursor || n.Anchor != n.Cursor) && (prev.Anchor != n.Anchor || prev.Cursor != n.Cursor) {
						emit(path, "TextSelectionChanged", "", 0, int32(0))
					}
				}
				if prev.Checked != n.Checked {
					emit(path, "StateChanged", "checked", flag(n.Checked), int32(0))
				}
				if prev.Mixed != n.Mixed {
					emit(path, "StateChanged", "indeterminate", flag(n.Mixed), int32(0))
				}
				if prev.Disabled != n.Disabled {
					emit(path, "StateChanged", "enabled", flag(!n.Disabled), int32(0))
					emit(path, "StateChanged", "sensitive", flag(!n.Disabled), int32(0))
				}
				if prev.modal != n.modal || prev.Role != n.Role || prev.Password != n.Password ||
					prev.ReadOnly != n.ReadOnly || len(prev.Actions) != len(n.Actions) {
					conn.Emit(cachePath, cache+".AddAccessible", n.item(path))
				}
			}
		}
	}
	if next.focus != "" && (old == nil || old.focus != next.focus) {
		emit(next.focus, "StateChanged", "focused", 1, int32(0))
	}
}

func flag(on bool) int32 {
	if on {
		return 1
	}
	return 0
}
