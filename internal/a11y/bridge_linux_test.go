//go:build !android

package a11y

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
)

func TestTree(t *testing.T) {
	const id = "\x00scope/\xff"
	p := Node{ID: id, Role: "text", Password: true, Value: "secret", Name: "P\x00\xff", ReadOnly: true}
	c := Node{ID: "tick", Role: "checkbox", Checked: true, Disabled: true, Mixed: true}
	first := build(Snapshot{Nodes: []Node{p, c, {ID: "hidden", Hidden: true}}}, ":1.2", nil)
	path := first.paths[id]
	field := first.objects[path]
	if !path.IsValid() || field.Name != "P��" || field.Description != "" || field.Value != "" || field.role().number != 40 || len(first.objects) != 4 {
		t.Fatal(field)
	}
	next := build(Snapshot{Modal: true, Nodes: []Node{c, p}}, ":1.2", first)
	if next.objects[path].index != 1 || !next.objects[window].modal || field.index != 0 {
		t.Fatal("unstable paths or mutated frame")
	}
	bits := next.objects[next.paths["tick"]].states()
	if bits[0]&(1<<4) == 0 || bits[0]&(1<<8) != 0 || bits[1]&1 == 0 {
		t.Fatal(bits)
	}
	empty := build(Snapshot{}, ":1.2", next)
	if build(Snapshot{Nodes: []Node{p}}, ":1.2", empty).paths[id] == path {
		t.Fatal("removed path reused")
	}
}

func TestCloseDuringUpdates(t *testing.T) {
	t.Setenv("AT_SPI_BUS_ADDRESS", "unix:path="+t.TempDir()+"/missing")
	b := Open(nil)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 1000 {
				b.Update(Snapshot{})
			}
			b.Close()
		})
	}
	wg.Wait()
	b.Close()
}

// GOI_ATSPI_LIVE=1 go test -count=1 -race ./internal/a11y -run TestRegistry
// Requires the AT-SPI launcher, registryd and Python GI Atspi bindings.
func TestRegistry(t *testing.T) {
	if os.Getenv("GOI_ATSPI_LIVE") != "1" {
		t.Skip("opt-in AT-SPI integration test")
	}
	if os.Getenv("GOI_ATSPI_PRIVATE") == "" {
		t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
		t.Setenv("AT_SPI_BUS_ADDRESS", "")
		t.Setenv("DISPLAY", "")
		t.Setenv("WAYLAND_DISPLAY", "")
		t.Setenv("GSETTINGS_BACKEND", "memory")
		t.Setenv("GIO_USE_VFS", "local")
		t.Setenv("GOI_ATSPI_PRIVATE", "1")
		cmd := exec.Command("dbus-run-session", "--", os.Args[0], "-test.run=^TestRegistry$", "-test.v", "-test.timeout=15s")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		return
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	// dbus-broker cannot use systemd activation inside dbus-run-session.
	registryd := os.Getenv("GOI_ATSPI_REGISTRYD")
	if registryd == "" {
		registryd = "/usr/libexec/at-spi2/at-spi2-registryd"
	}
	reg := exec.CommandContext(ctx, registryd)
	if err := reg.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { reg.Process.Kill(); reg.Wait() }()
	client, err := connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	for {
		var ready bool
		if err := client.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, registry).Store(&ready); err != nil {
			t.Fatal(err)
		}
		if ready {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	const key = "a/\x00b"
	s := Snapshot{Title: "Goi test", Nodes: []Node{
		{ID: key, Role: "slider", Name: "Gain", Description: "Level", Value: "25%", X: 4, Width: 30, Actions: []string{"focus", "increment", "decrement"}},
		{ID: "ok", Role: "button", Name: "OK", Actions: []string{"focus", "activate"}},
	}}
	callbacks := make(chan string, 8)
	b := Open(func(id, a string) bool { callbacks <- id + ":" + a; return true })
	defer b.Close()
	b.Update(s)
	go func() {
		select {
		case <-ctx.Done():
		case got := <-callbacks:
			if got != key+":focus" {
				t.Errorf("focus: %q", got)
				return
			}
			focused := Snapshot{Title: s.Title, Nodes: []Node{s.Nodes[0], s.Nodes[1]}}
			focused.Nodes[0].Focused = true
			b.Update(focused)
		}
	}()
	probe := exec.CommandContext(ctx, "python3", "-c", `
import gi, time
gi.require_version("Atspi", "2.0")
from gi.repository import Atspi, GLib
Atspi.init()
d = Atspi.get_desktop(0)
def wait_for(predicate):
    for i in range(300):
        GLib.MainContext.default().iteration(False)
        if predicate(): return
        time.sleep(.01)
    raise AssertionError("timed out")
wait_for(lambda: d.get_child_count() == 1)
app = d.get_child_at_index(0)
assert app.get_name() == "Goi test" and app.get_role() == Atspi.Role.APPLICATION
w = app.get_child_at_index(0)
assert w.get_child_count() == 2 and w.get_role() == Atspi.Role.FRAME
n = w.get_child_at_index(0)
assert n.get_name() == "Gain" and n.get_role() == Atspi.Role.SLIDER
assert n.get_attributes()["value"] == "25%" and "Level" in n.get_description()
assert n.get_extents(Atspi.CoordType.WINDOW).width == 30
assert n.get_n_actions() == 3 and n.get_action_name(1) == "increment"
events = []
listener = Atspi.EventListener.new(lambda e, data: events.append(e.detail1), None)
listener.register("object:state-changed:focused")
assert n.grab_focus()
wait_for(lambda: 1 in events)
assert n.get_state_set().contains(Atspi.StateType.FOCUSED)
assert n.do_action(1) and n.do_action(2)
assert w.get_child_at_index(1).do_action(1)
`)
	if out, err := probe.CombinedOutput(); err != nil || bytes.Contains(out, []byte("Error in GetItems")) {
		t.Fatalf("%v: %s", err, out)
	} else if len(out) > 0 {
		t.Log(string(out))
	}
	for _, want := range []string{key + ":increment", key + ":decrement", "ok:activate"} {
		select {
		case got := <-callbacks:
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
