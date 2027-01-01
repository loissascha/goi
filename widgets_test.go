//go:build !sdl3

package goi

import (
	"testing"
	"time"
)

func widgetFrames(t testing.TB, frame func(*UI)) (*windowState, func()) {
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

func TestMirroredNavigation(t *testing.T) {
	selected := 0
	var fired string
	s, draw := widgetFrames(t, func(u *UI) {
		u.Direction = RightToLeft
		u.Tabs("tabs", []string{"A", "B", "C"}, &selected)
		fired = u.Toolbar([]Tool{{ID: "first", Width: 86}, {ID: "second", Width: 100}})
	})
	if s.hit(360, 80) != "first" || s.hit(250, 80) != "second" {
		t.Fatal(s.targets)
	}
	s.tab(false, 300)
	s.send("tabs", action{key: keyLeft})
	draw()
	if selected != 1 {
		t.Fatal(selected)
	}
	s.button(35, 33, true)
	s.button(35, 33, false)
	draw()
	if selected != 2 {
		t.Fatal(selected)
	}
	s.tab(false, 300)
	if s.focus != "first" {
		t.Fatal(s.focus)
	}
	s.button(250, 80, true)
	s.button(250, 80, false)
	draw()
	if fired != "second" {
		t.Fatal(fired)
	}
}

func TestFileDragGesture(t *testing.T) {
	path := t.TempDir()
	var clicked, started bool
	s, draw := widgetFrames(t, func(u *UI) {
		clicked = u.Button("source", "Files")
		started = u.DragFiles("source", []string{path})
	})
	calls := 0
	s.driver.DragFiles = func(data []byte) bool { calls++; return len(data) > 0 }
	s.button(40, 34, true)
	s.motion(43, 34)
	draw()
	if started || calls != 0 {
		t.Fatal("jitter started drag")
	}
	s.motion(44, 34)
	draw()
	if !started || calls != 1 || s.capture != "" {
		t.Fatal("missing handoff")
	}
	s.button(44, 34, false)
	draw()
	if started || clicked || calls != 1 {
		t.Fatal("release activated source")
	}
	s.button(40, 34, true)
	s.button(40, 34, false)
	draw()
	if !clicked || calls != 1 {
		t.Fatal("lost ordinary click")
	}
}

func TestOnDemandWidgetDeadlines(t *testing.T) {
	for _, kind := range []string{"spinner", "toast", "tooltip"} {
		t.Run(kind, func(t *testing.T) {
			s, draw := widgetFrames(t, func(u *UI) {
				switch kind {
				case "spinner":
					u.Spinner("Busy")
				case "toast":
					u.Toast("Done", time.Hour)
				case "tooltip":
					u.Button("button", "Files")
					u.Tooltip("button", "Open files", TooltipOptions{Delay: time.Hour})
				}
			})
			a := NewApp(AppOptions{})
			defer a.cancel()
			s.onDemand = true
			s.redraw = &redrawState{app: a}
			defer s.redraw.stop()
			s.motion(45, 34)
			draw()
			s.redraw.mu.Lock()
			defer s.redraw.mu.Unlock()
			if s.redraw.deadline.IsZero() {
				t.Fatal("missing deadline")
			}
		})
	}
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

func TestBadgeBounds(t *testing.T) {
	hits := 0
	s, draw := widgetFrames(t, func(u *UI) {
		if u.Button("mail", "Mail") {
			hits++
		}
		if b, ok := u.WidgetBounds("mail"); !ok || b.W <= 0 || b.H != u.Theme.Height {
			t.Fatal(b, ok)
		}
		if _, ok := u.WidgetBounds("other"); ok {
			t.Fatal("future widget")
		}
		u.Badge("mail", "3")
		u.Button("other", "Next")
		u.Badge("other", "")
	})
	b := s.targets[0].box
	s.button(b.X+b.W-9, b.Y+9, true)
	s.button(b.X+b.W-9, b.Y+9, false)
	draw()
	if hits != 1 || len(s.targets) != 2 {
		t.Fatal(hits, len(s.targets))
	}
}

func BenchmarkBadgedButton(b *testing.B) {
	_, draw := widgetFrames(b, func(u *UI) { u.Button("mail", "Inbox"); u.Badge("mail", "9") })
	draw()
	for b.Loop() {
		draw()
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

func TestScrollAreaWidthTracksOverflow(t *testing.T) {
	var full, width, extra float32
	calls := 0
	_, draw := widgetFrames(t, func(u *UI) {
		full = u.AvailableWidth()
		u.ScrollArea("area", 80, nil, func(child *UI) {
			calls++
			width = child.AvailableWidth()
			child.Button("button", "Button")
			child.Space(extra)
		}, ScrollbarStyle{Width: 24})
	})
	if width != full {
		t.Fatalf("initial width %v, want %v", width, full)
	}
	for _, height := range []float32{100, 0} {
		extra = height
		draw()
		draw()
		want := full
		if extra > 0 {
			want -= 24
		}
		if width != want {
			t.Fatalf("extra height %v: width %v, want %v", extra, width, want)
		}
	}
	if calls != 5 {
		t.Fatalf("layout ran %d times in 5 frames", calls)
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
		u.Table("table", TableColumns("Name", "Value"), rows, &selected, 76)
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

func TestTableCustomHeights(t *testing.T) {
	selected := -1
	s, draw := widgetFrames(t, func(u *UI) {
		u.Table("table", TableColumns("Name"), make([][]string, 5), &selected, 90,
			TableStyle{HeaderHeight: 50, RowHeight: 20})
	})
	for _, click := range []struct {
		y    float32
		want int
	}{{65, -1}, {74, 0}, {95, 1}} {
		s.button(40, click.y, true)
		s.button(40, click.y, false)
		draw()
		if selected != click.want {
			t.Fatalf("click at %v selected %d, want %d", click.y, selected, click.want)
		}
	}
	s.send("table", action{key: keyEnd})
	draw()
	if selected != 4 || s.views[0].offset != 60 {
		t.Fatalf("selection %d offset %v", selected, s.views[0].offset)
	}
}

func TestTableWidths(t *testing.T) {
	cols := []TableColumn{{Width: Fixed(0)}, {Width: Fixed(80)}, {}, {Width: Flex(2)}, {Width: Fixed(40)}}
	for _, tc := range []struct {
		available float32
		want      []float32
	}{
		{300, []float32{0, 80, 60, 120, 40}},
		{60, []float32{0, 40, 0, 0, 20}},
	} {
		cells := tableCells(Rect{X: 12, W: tc.available}, cols, 12)
		x := float32(12)
		for i, c := range cells {
			if c.x != x || c.width != tc.want[i] || c.bounds(Rect{}).W < 0 {
				t.Fatalf("available %v: cell %d = %+v", tc.available, i, c)
			}
			x += tc.want[i]
		}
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
