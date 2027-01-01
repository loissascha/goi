//go:build !sdl3

package goi

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/loissascha/goi/internal/a11y"
)

type recordingBridge struct{ a11y.Snapshot }

func (b *recordingBridge) Update(s a11y.Snapshot) { b.Snapshot = s }
func (b *recordingBridge) Close()                 {}

func TestReaderRanges(t *testing.T) {
	value := float32(10)
	text := "e\u0301 שלום"
	var ed TextEditor
	r, b, draw := readerFrames(t, func(u *UI) {
		u.Slider("level", &value, 0, 100, SliderOptions{Step: 5})
		u.TextField("field", "Title", &text, TextFieldOptions{Editor: &ed})
	})
	if r.request("level", "value:NaN") || r.request("level", "value:101") || !r.request("level", "value:39") {
		t.Fatal("range validation")
	}
	draw()
	if value != 40 || len(b.Nodes[1].Characters) == 0 {
		t.Fatal(value, b.Nodes)
	}
	if !r.request("field", "select:1:3") {
		t.Fatal("selection rejected")
	}
	draw()
	if ed.Anchor != 0 || ed.Cursor != 3 {
		t.Fatal(ed)
	}
}

func TestReaderItemsAndMenu(t *testing.T) {
	selected := -1
	opened := false
	r, b, draw := readerFrames(t, func(u *UI) {
		u.MenuBar("menu", []MenuItem{{Label: "File", Submenu: []MenuItem{{Label: "New", Action: func() { opened = true }}}}})
		u.ListView("list", []string{"A", "B", "C", "D", "E", "F"}, &selected, 72)
	})
	activate := func(name string) {
		t.Helper()
		for _, n := range b.Nodes {
			if n.Name == name && r.request(n.ID, "activate") {
				draw()
				return
			}
		}
		t.Fatalf("no %q in %+v", name, b.Nodes)
	}
	if len(b.Nodes) >= 7 {
		t.Fatal("offscreen rows materialized")
	}
	activate("B")
	if selected != 1 {
		t.Fatal(selected)
	}
	activate("File")
	if len(b.Nodes) != 1 {
		t.Fatalf("popup leaked controls: %+v", b.Nodes)
	}
	activate("New")
	if !opened {
		t.Fatal("missing menu activation")
	}
}

func readerFrames(t *testing.T, frame func(*UI)) (*screenReader, *recordingBridge, func()) {
	t.Helper()
	s, draw := widgetFrames(t, frame)
	b := &recordingBridge{}
	s.reader = &screenReader{bridge: b}
	draw()
	return s.reader, b, draw
}

func TestReaderValuesAndPrivacy(t *testing.T) {
	password := "private"
	text := strings.Repeat("湖", 1800)
	r, b, draw := readerFrames(t, func(u *UI) {
		u.Label("Account")
		u.TextField("pass", "Password", &password, TextFieldOptions{Password: true})
		u.Describe("pass", Accessible{Name: "Access code", Value: password, Role: RoleButton})
		u.TextArea("body", "Notes", &text, 88, TextAreaOptions{ReadOnly: true})
		u.Disabled(true, func(d *UI) { d.Button("save", "Save") })
		u.Widget("hidden", 0, nil)
	})
	if len(b.Nodes) != 5 || b.Nodes[0].Name != "Account" {
		t.Fatal(len(b.Nodes))
	}
	pass := b.Nodes[1]
	if pass.Name != "Access code" || pass.Role != "text" || !pass.Password || pass.Value != "" {
		t.Fatal("password metadata")
	}
	n := b.Nodes[2]
	if !n.ReadOnly || !utf8.ValidString(n.Value) || len(n.Value) > 4099 || !strings.HasSuffix(n.Value, "…") {
		t.Fatal("invalid text preview")
	}
	if r.request("pass", "activate") || r.request("save", "activate") || r.request("hidden", "focus") || !r.request("body", "focus") {
		t.Fatal("incorrect action availability")
	}
	draw()
	if !b.Nodes[2].Focused || n.Focused {
		t.Fatal("focus snapshot")
	}
}

func TestReaderActions(t *testing.T) {
	var checked, disabled bool
	quality := float32(52)
	format := 0
	clicks := 0
	r, b, draw := readerFrames(t, func(u *UI) {
		u.Disabled(disabled, func(d *UI) { d.Checkbox("check", "Enabled", &checked) })
		u.Slider("q", &quality, 0, 100, SliderOptions{Step: 1})
		u.Tabs("format", []string{"JPEG", "PNG"}, &format)
		u.Scope("row", func(c *UI) {
			if c.Widget("play", 32, nil).Clicked {
				clicks++
			}
			c.Describe("play", Accessible{Name: "Play", Role: RoleButton, Description: "Preview"})
		})
	})
	play := b.Nodes[3]
	if play.Name != "Play" || play.Description != "Preview" || play.ID == "play" {
		t.Fatal(play)
	}
	for _, q := range [][2]string{{"check", "activate"}, {"q", "increment"}, {"format", "decrement"}, {play.ID, "activate"}, {play.ID, "activate"}, {"check", "activate"}} {
		if !r.request(q[0], q[1]) {
			t.Fatal(q)
		}
	}
	draw()
	if !checked || !b.Nodes[0].Checked || quality != 52 {
		t.Fatal(b.Nodes)
	}
	draw()
	draw()
	if quality != 53 || b.Nodes[1].Value != "53" || format != 1 || b.Nodes[2].Value != "PNG" {
		t.Fatal(b.Nodes)
	}
	draw()
	draw()
	if clicks != 2 || !b.Nodes[3].Focused {
		t.Fatal(clicks, b.Nodes)
	}
	disabled = true
	draw()
	if !checked {
		t.Fatal("queued action bypassed disabled state")
	}
	r.close()
	if r.request("q", "increment") {
		t.Fatal("request after close")
	}
}

func TestReaderOverlayIsolation(t *testing.T) {
	for _, panel := range []bool{false, true} {
		open := false
		r, b, draw := readerFrames(t, func(u *UI) {
			if u.Button("open", "Open") {
				open = true
			}
			content := func(p *UI) {
				if p.Button("ok", "OK") {
					open = false
				}
			}
			if panel {
				u.Popover("open", &open, content)
			} else {
				u.Modal("dialog", &open, ModalOptions{}, content)
			}
			u.Label("Page")
		})
		if !r.request("open", "activate") || !r.request("open", "activate") {
			t.Fatal("open")
		}
		draw()
		if !b.Modal || len(b.Nodes) != 1 || b.Nodes[0].Name != "OK" || !b.Nodes[0].Focused || r.request("open", "activate") {
			t.Fatal(b.Nodes)
		}
		if !r.request(b.Nodes[0].ID, "activate") {
			t.Fatal("confirm")
		}
		draw()
		draw()
		if open || b.Modal || !b.Nodes[0].Focused || len(b.Nodes) != 2 {
			t.Fatal(b.Nodes)
		}
	}
}

func TestMirroredTabActions(t *testing.T) {
	selected := 0
	r, b, draw := readerFrames(t, func(u *UI) {
		u.Direction = RightToLeft
		u.Tabs("tabs", []string{"A", "B", "C"}, &selected)
	})
	if !r.request("tabs", "increment") {
		t.Fatal("increment")
	}
	draw()
	if selected != 1 || b.Nodes[0].Value != "B" {
		t.Fatal(selected, b.Nodes)
	}
}
