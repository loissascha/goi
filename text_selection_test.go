//go:build !sdl3

package goi

import (
	"strings"
	"testing"
	"time"

	"github.com/loissascha/goi/internal/backend"
)

func TestTouchWordSelection(t *testing.T) {
	text := "one été three"
	var ed TextEditor
	s, draw := widgetFrames(t, func(u *UI) { u.TextArea("edit", "", &text, 150, TextAreaOptions{Editor: &ed}) })
	w := backend.Config{Input: s.backendInput(), Scale: 1}
	var touch backend.Touch
	x := 34 + s.cache.width("one é", 1)
	now := time.Now()
	touch.Handle(&w, func() {}, "pointerdown", 1, x, 36, now)
	if !touch.Hold(&w) || !w.Input.Multiline() {
		t.Fatal("hold did not focus multiline editor")
	}
	draw()
	if got := ed.SelectedText(text); got != "été" {
		t.Fatal(got)
	}
	x = 34 + s.cache.width("one été t", 1)
	touch.Handle(&w, func() {}, "pointermove", 1, x, 36, now)
	touch.Handle(&w, func() {}, "pointerup", 1, x, 36, now)
	draw()
	if got := ed.SelectedText(text); got != "été three" {
		t.Fatal(got)
	}
	if touch.Hold(&w) {
		t.Fatal("hold after release")
	}
}

func TestTouchHandlesAndClipboard(t *testing.T) {
	for _, area := range []bool{false, true} {
		text := "one été three"
		var ed TextEditor
		s, draw := widgetFrames(t, func(u *UI) {
			if area {
				u.TextArea("edit", "", &text, 150, TextAreaOptions{Editor: &ed})
			} else {
				u.TextField("edit", "", &text, TextFieldOptions{Editor: &ed})
			}
		})
		in := s.backendInput()
		s.wantHandles = true
		s.focus = "edit"
		ed.Select(len("one été"), len("one "))
		draw()
		h := in.TextHandles()
		if !h.Selected || h.Start[2] <= 0 || h.End[0] <= h.Start[0] {
			t.Fatalf("invalid geometry %+v", h)
		}
		y := h.Start[1] + h.Start[2]/2
		in.MoveHandle(-1, 0, y)
		draw()
		if got := ed.SelectedText(text); got != "one été" {
			t.Fatal(got)
		}
		in.MoveHandle(1, 370, y)
		draw()
		if got := ed.SelectedText(text); got != text {
			t.Fatal(got)
		}
		in.MoveHandle(-1, h.Start[0], y)
		in.MoveHandle(1, h.End[0], y)
		draw()
		if got := ed.SelectedText(text); got != "été" {
			t.Fatal(got)
		}
		var clip string
		writeOK := false
		s.copyText = func(v string) bool { clip = v; return writeOK }
		in.Key(keyCut, false)
		draw()
		if clip != "été" || text != "one été three" {
			t.Fatal("failed cut lost text", clip, text)
		}
		writeOK = true
		in.Key(keyCut, false)
		draw()
		if text != "one  three" || in.TextHandles().Selected {
			t.Fatal(text)
		}
		in.MoveHandle(2, 0, y)
		in.Paste(func() (string, error) { return clip, nil })
		draw()
		if text != "étéone  three" {
			t.Fatal(text)
		}
		in.Blur()
		if in.TextHandles() != (backend.TextHandles{}) {
			t.Fatal("handles survived blur")
		}
	}
}

func TestTouchReadOnlyAndPassword(t *testing.T) {
	for _, password := range []bool{true, false} {
		text := "one two"
		s, draw := widgetFrames(t, func(u *UI) { u.TextField("edit", "", &text, TextFieldOptions{Password: password, ReadOnly: !password}) })
		in := s.backendInput()
		s.wantHandles = true
		if !in.PressWord(40, 36) {
			t.Fatal("hold missed field")
		}
		in.Button(40, 36, false)
		draw()
		h := in.TextHandles()
		if !h.Selected || h.Password != password || h.ReadOnly == password {
			t.Fatal(h)
		}
		var clip string
		s.copyText = func(v string) bool { clip = v; return true }
		in.Key(keyCopy, false)
		in.Key(keyCut, false)
		draw()
		if text != "one two" || password && clip != "" || !password && clip != "one" {
			t.Fatal(text, clip)
		}
	}
}

func TestSelectionUnits(t *testing.T) {
	for _, tt := range []struct {
		text string
		at   int
		want string
	}{
		{"", 0, ""}, {"écho_42!", 2, "écho_42"}, {"a\u0301bc.", 1, "a\u0301bc"},
		{"one... two", 4, "..."}, {"一二  三", 0, "一二"}, {"a  b", 1, "  "},
		{"a\n\nb", 2, ""}, {"a\n", 2, ""}, {"é", 2, "é"},
	} {
		lo, hi := selectionUnit(tt.text, tt.at, 2, false)
		if got := tt.text[lo:hi]; got != tt.want {
			t.Errorf("%q at %d: %q, want %q", tt.text, tt.at, got, tt.want)
		}
	}
}

func TestTextClickSequence(t *testing.T) {
	var c clickSequence
	now := time.Now()
	for _, tc := range []struct {
		id    string
		x     float32
		delay int
		shift bool
		want  uint8
	}{
		{"a", 1, 0, false, 1}, {"a", 2, 100, false, 2}, {"a", 2, 200, false, 3}, {"a", 2, 100, false, 1},
		{"a", 2, 501, false, 1}, {"b", 2, 100, false, 1}, {"b", 9, 100, false, 1}, {"b", 9, 100, true, 1}, {"b", 9, 100, false, 1},
	} {
		now = now.Add(time.Duration(tc.delay) * time.Millisecond)
		if got := c.press(tc.id, tc.x, 10, now, tc.shift); got != tc.want {
			t.Fatalf("%+v got %d", tc, got)
		}
	}
}

func TestTextSelectionGestures(t *testing.T) {
	for _, kind := range []string{"field", "area", "custom", "read-only"} {
		t.Run(kind, func(t *testing.T) {
			text := "one été three"
			var ed TextEditor
			s, draw := widgetFrames(t, func(u *UI) {
				switch kind {
				case "custom":
					u.Widget("edit", 48, nil)
					ed.HitTest = func(line string, x, y float32) int { return u.TextIndexAt(line, x-12) }
					u.EditText("edit", &text, &ed)
					ed.HitTest = nil
				case "area":
					u.TextArea("edit", "", &text, 150, TextAreaOptions{Editor: &ed})
				default:
					u.TextField("edit", "", &text, TextFieldOptions{Editor: &ed, ReadOnly: kind == "read-only"})
				}
			})
			x := func(prefix string) float32 { return 34 + s.cache.width(prefix, 1) }
			click := func() { s.button(x("one é"), 36, true); s.button(x("one é"), 36, false) }
			check := func(want string) {
				t.Helper()
				draw()
				if got := ed.SelectedText(text); got != want {
					t.Fatalf("got %q want %q (%+v)", got, want, ed)
				}
			}
			click()
			s.button(x("one é"), 36, true)
			check("été")
			s.motion(x("one été t"), 36)
			check("été three")
			s.motion(x("o"), 36)
			check("one été")
			s.button(x("o"), 36, false)
			check("one été")
			if ed.Anchor <= ed.Cursor {
				t.Fatal("lost reverse drag")
			}
			click()
			click()
			click()
			check(text)
			s.mods = ModShift
			s.button(x("one")-2, 36, true)
			s.button(x("one")-2, 36, false)
			check("one")
			s.mods = 0
			s.send("edit", action{key: keyDeleteWordRight})
			draw()
			if kind == "read-only" {
				if text != "one été three" {
					t.Fatal(text)
				}
			} else if text != " été three" {
				t.Fatal(text)
			}
		})
	}
}

func TestTripleDragWrappedLines(t *testing.T) {
	middle := strings.Repeat("word ", 14)
	text := "first\n" + middle + "\nlast"
	var ed TextEditor
	s, draw := widgetFrames(t, func(u *UI) { u.TextArea("body", "", &text, 240, TextAreaOptions{Editor: &ed, LineHeight: 24}) })
	last := len(s.views[0].textLayout.lines) - 1
	if last < 3 {
		t.Fatal("expected soft wrap")
	}
	for range 2 {
		s.button(46, 82, true)
		s.button(46, 82, false)
	}
	s.button(46, 82, true)
	draw()
	if ed.SelectedText(text) != middle {
		t.Fatal(ed.SelectedText(text))
	}
	s.motion(46, 36+24*float32(last))
	draw()
	if ed.SelectedText(text) != middle+"\nlast" {
		t.Fatal(ed.SelectedText(text))
	}
	s.button(46, 36, false)
	draw()
	if ed.SelectedText(text) != "first\n"+middle || ed.Cursor != 0 {
		t.Fatal(ed)
	}
}

func TestNumericAndPasswordSelection(t *testing.T) {
	password := "héllo world"
	gain := float32(-12.5)
	count := -123
	s, draw := widgetFrames(t, func(u *UI) {
		u.TextField("password", "", &password, TextFieldOptions{Password: true})
		u.FloatField("gain", &gain, -60, 12)
		u.NumberField("count", &count, -500, 500)
	})
	s.copyText = func(string) bool { t.Fatal("password copied"); return true }
	for j, want := range []int{len(password), 5, 4} {
		y := float32(36 + 46*j)
		for range 2 {
			s.button(45, y, true)
			s.button(45, y, false)
		}
		draw()
		if s.selection.anchor != 0 || s.selection.cursor != want {
			t.Fatalf("row %d: %+v", j, s.selection)
		}
		if j == 0 {
			s.send("password", action{key: keyCut})
			draw()
			if password != "héllo world" {
				t.Fatal(password)
			}
		}
	}
}

func TestGridEditorWordSelection(t *testing.T) {
	var selected Selection
	var result GridResult
	source := GridSource{Count: 1, Row: func(int) CollectionItem { return CollectionItem{ID: "row"} }, Text: func(int, string) string { return "first second" }}
	columns := []GridColumn{{ID: "name", Width: 230, Editable: true}}
	s, draw := widgetFrames(t, func(u *UI) { result = u.DataGrid("grid", columns, source, &selected, 180) })
	double := func() {
		for range 2 {
			s.button(41, 74, true)
			s.button(41, 74, false)
			draw()
		}
	}
	double()
	if !s.editing() {
		t.Fatal("double click did not start editing")
	}
	double()
	s.send(s.focus, action{text: "new"})
	s.send(s.focus, action{key: keyEnter})
	draw()
	if result.Edit == nil || result.Edit.Text != "new second" {
		t.Fatal(result.Edit)
	}
}

func TestWordDeleteUndo(t *testing.T) {
	text := "café 雪"
	ed := TextEditor{Anchor: len(text), Cursor: len(text)}
	s, draw := widgetFrames(t, func(u *UI) { u.TextField("edit", "", &text, TextFieldOptions{Editor: &ed}) })
	s.focus = "edit"
	s.send("edit", action{key: keyDeleteWordLeft})
	draw()
	if text != "café " {
		t.Fatal(text)
	}
	s.send("edit", action{undo: true})
	draw()
	if text != "café 雪" || ed.Cursor != len(text) {
		t.Fatal(text, ed)
	}
	s.send("edit", action{key: keyHome})
	s.send("edit", action{key: keyDeleteWordRight})
	draw()
	if text != " 雪" {
		t.Fatal(text)
	}
}
