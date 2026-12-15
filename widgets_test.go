//go:build !sdl3

package goi

import (
	"testing"
	"time"
)

func widgetFrames(t *testing.T, frame func(*UI)) (*windowState, func()) {
	t.Helper()
	cache, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cache.close)
	s := &windowState{cache: cache, theme: Dark(), frame: frame}
	r := &Renderer{}
	r.commands.ResetAtlas()
	draw := func() {
		t.Helper()
		r.commands.Begin(400, 300, 1)
		if _, _, err := s.draw(r, 400, 300, 1); err != nil {
			t.Fatal(err)
		}
	}
	draw()
	return s, draw
}

func TestIconWidgets(t *testing.T) {
	icon, err := NewSVGIcon([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="2"><path d="M2 8 L14 8"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	var quick, save bool
	s, draw := widgetFrames(t, func(u *UI) {
		u.Icon(icon, 24)
		u.IconLabel(icon, "File")
		u.Theme.Text = u.Theme.Accent
		quick = u.IconButton("quick", icon, "")
		save = u.IconButton("save", icon, "Save")
	})
	if len(s.targets) != 2 || s.targets[0].box.Y != 20+24+8+38+8 {
		t.Fatalf("unexpected icon layout: %+v", s.targets)
	}
	texture := s.cache.icons[iconKey{icon, 16}]
	if texture == nil || texture.tint.R != float32(Dark().Accent.R)/255 {
		t.Fatal("button did not tint the label mask")
	}
	s.button(30, 110, true)
	s.button(30, 110, false)
	s.send("save", action{key: keySpace})
	draw()
	if !quick || !save {
		t.Fatal("expected pointer and keyboard activation")
	}
	if len(s.cache.icons) != 2 || s.cache.icons[iconKey{icon, 16}] != texture {
		t.Fatal("expected one cached mask per size across frames")
	}
}

func TestTabsFocusAndTooltip(t *testing.T) {
	page := 0
	s, draw := widgetFrames(t, func(u *UI) {
		u.Tabs("pages", []string{"One", "Two", "Three"}, &page)
		u.Tooltip("pages", "Choose a page")
		u.Button("next", "Next")
	})
	s.button(360, 30, true)
	s.button(360, 30, false)
	draw()
	if page != 2 || s.hoverID != "pages" {
		t.Fatalf("page %d, hover %q", page, s.hoverID)
	}
	s.hoverSince = time.Now().Add(-time.Second)
	s.motion(350, 30)
	draw()
	if time.Since(s.hoverSince) >= time.Second {
		t.Fatal("moving over the strip should restart the tooltip delay")
	}
	s.hoverSince = time.Now().Add(-time.Second)
	s.send("pages", action{key: keyRight})
	draw()
	s.tab(false, 300)
	if page != 0 || s.focus != "next" || len(s.targets) != 2 {
		t.Fatalf("page %d, focus %q", page, s.focus)
	}
}

func TestNestedScrollingClipsAndRevealsFocus(t *testing.T) {
	var offset float32
	selected := -1
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea("outer", 100, &offset, func(child *UI) {
			cols := child.Columns(2)
			cols[0].ListView("list", []string{"a", "b", "c", "d"}, &selected, 76)
			cols[0].Button("middle", "Middle")
			cols[0].Button("last", "Last")
		})
		u.Button("footer", "Footer")
	})
	if s.hit(35, 135) != "footer" || s.hit(35, 124) != "" {
		t.Fatal("clipped controls intercepted a click")
	}
	s.motion(35, 30)
	s.wheel(50)
	s.wheel(40)
	draw()
	if offset != 14 || s.scroll != 0 {
		t.Fatalf("outer %v, window %v", offset, s.scroll)
	}
	s.button(35, 30, true)
	s.button(35, 30, false)
	draw()
	if selected != 2 {
		t.Fatalf("scrolled click selected %d", selected)
	}
	s.tab(false, 300)
	s.tab(false, 300)
	draw()
	if s.focus != "last" || s.hit(35, 110) != "last" || offset != 68 {
		t.Fatalf("focus %q, offset %v", s.focus, offset)
	}
	s.button(374, 110, true)
	s.motion(374, -20)
	s.button(374, -20, false)
	draw()
	if offset != 0 || s.focus != "last" {
		t.Fatalf("drag offset %v, focus %q", offset, s.focus)
	}
}

func TestTableHeaderAndKeyboard(t *testing.T) {
	selected := -1
	rows := [][]string{{"one", "a"}, {"two"}, {"three", "c"}}
	s, draw := widgetFrames(t, func(u *UI) {
		u.Table("table", []string{"Name", "Value"}, rows, &selected, 76)
	})
	s.button(30, 40, true)
	s.button(30, 40, false)
	draw()
	if selected != -1 {
		t.Fatal("header selected a row")
	}
	s.send("table", action{key: keyEnd})
	draw()
	if selected != 2 || s.views[0].offset != 76 {
		t.Fatal("last row not revealed")
	}
	rows = rows[:1]
	draw()
	if selected != -1 || s.views[0].offset != 0 {
		t.Fatal("stale selection or scroll after shrinking table")
	}
}

func TestTextAreaMultilineSelectionAndPaste(t *testing.T) {
	text := "ab"
	s, draw := widgetFrames(t, func(u *UI) { u.TextArea("notes", "", &text, 56) })
	s.focus = "notes"
	s.send("notes", action{key: keyEnter})
	s.send("notes", action{text: "é\r\n界"})
	draw()
	if text != "ab\né\n界" || s.views[0].offset != 24 {
		t.Fatalf("text %q, offset %v", text, s.views[0].offset)
	}
	s.send("notes", action{key: keyHome})
	s.send("notes", action{key: keyUp, shift: true})
	s.send("notes", action{text: "X"})
	draw()
	if text != "ab\nX界" {
		t.Fatalf("multiline replace %q", text)
	}
	s.button(32, 26, true)
	s.button(32, 26, false)
	s.send("notes", action{text: "!"})
	draw()
	if text != "!ab\nX界" {
		t.Fatalf("click inserted at wrong line: %q", text)
	}
}

func TestResponsiveColumnsKeepFocusAndScrollExtent(t *testing.T) {
	cache, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.close()
	var text string
	s := windowState{cache: cache, theme: Dark(), frame: func(ui *UI) {
		left, right := ui, ui
		if ui.Width > 300 {
			cols := ui.Columns(2)
			left, right = cols[0], cols[1]
		}
		left.Label("Name")
		right.TextField("name", "", &text)
		right.Label("Details")
	}}
	r := &Renderer{}
	r.commands.ResetAtlas()
	draw := func(width int) {
		r.commands.Begin(width, 100, 1)
		if _, _, err := s.draw(r, float32(width), 100, 1); err != nil {
			t.Fatal(err)
		}
	}
	draw(400)
	// No footer: the frame itself must finish the open columns for scrolling.
	if s.limit != 24 {
		t.Fatalf("scroll limit %v, want 24", s.limit)
	}
	s.button(225, 35, true)
	s.button(225, 35, false)
	draw(250)
	s.send(s.focus, action{text: "a"})
	draw(400)
	if s.focus != "name" || text != "a" {
		t.Fatalf("focus=%q text=%q", s.focus, text)
	}
}
