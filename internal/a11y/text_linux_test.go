//go:build !android

package a11y

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestTextOffsets(t *testing.T) {
	b := new(bridge)
	tr := build(Snapshot{Origin: Origin{X: 10, Y: 20, Scale: 2}, Nodes: []Node{
		{ID: "editor", Role: "textarea", Value: "😀 café\nשלום", Anchor: len("😀 café"), Cursor: len("😀 "), Characters: []Character{{Start: 5, End: 6, X: 5, Y: 7, Width: 8, Height: 16}}},
		{ID: "secret", Role: "text", Password: true, Value: "private"},
	}}, "test", nil)
	b.tree.Store(tr)
	msg := func(id string) dbus.Message {
		return dbus.Message{Headers: map[dbus.HeaderField]dbus.Variant{dbus.FieldPath: dbus.MakeVariant(tr.paths[id])}}
	}
	m := msg("editor")
	if x, y, w, h, err := b.characterExtents(m, 2, 0); err != nil || x != 20 || y != 34 || w != 16 || h != 32 {
		t.Fatal(x, y, w, h, err)
	}
	if at, err := b.offsetAtPoint(m, 21, 35, 0); err != nil || at != 2 {
		t.Fatal(at, err)
	}
	if a, z, err := b.getSelection(m, 0); err != nil || a != 2 || z != 6 {
		t.Fatal(a, z, err)
	}
	if s, err := b.getText(m, 7, -1); err != nil || s != "שלום" {
		t.Fatal(s, err)
	}
	if s, a, z, err := b.stringAt(m, 4, 1); err != nil || s != "café" || a != 2 || z != 6 {
		t.Fatal(s, a, z, err)
	}
	if s, err := b.getText(msg("secret"), 0, -1); s != "" || err == nil {
		t.Fatal("password exposed")
	}
}
