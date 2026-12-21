package goi

import "testing"

func TestSurroundingDelete(t *testing.T) {
	for _, tt := range []struct {
		codePoints bool
		want       string
	}{
		{false, "A界B"}, // a surrogate pair on each side
		{true, "界"},
	} {
		text := "A🙂界🎵B"
		s := selection{anchor: len("A🙂界"), cursor: len("A🙂")}
		s.apply(&text, action{deletion: &surroundingDelete{2, 2, tt.codePoints}}, nil)
		if text != tt.want || text[s.cursor:s.anchor] != "界" {
			t.Fatal(text, s)
		}
	}
}

func TestSelectionEditing(t *testing.T) {
	text := "a界☀b"
	s := selection{anchor: len(text), cursor: len(text)}
	s.apply(&text, action{key: keyLeft}, nil)
	for range 2 {
		s.apply(&text, action{key: keyLeft, shift: true}, nil)
	}
	s.apply(&text, action{key: keyCut}, func(string) bool { return false })
	if text != "a界☀b" {
		t.Fatal("failed clipboard write deleted the selection")
	}
	var copied string
	s.apply(&text, action{key: keyCut}, func(v string) bool { copied = v; return true })
	if copied != "界☀" || text != "ab" || s.cursor != 1 || s.anchor != 1 {
		t.Fatalf("cut %q from %q: %+v", copied, text, s)
	}
	s.apply(&text, action{key: keySelectAll}, nil)
	s.apply(&text, action{text: "é\r\n🙂"}, nil)
	if text != "é🙂" || s.cursor != len(text) || s.anchor != s.cursor {
		t.Fatal("paste did not replace selection as one line")
	}
	s.apply(&text, action{key: keyBackspace}, nil)
	if text != "é" {
		t.Fatalf("split a rune: %q", text)
	}
}

func TestCaptureRequiresReleaseInside(t *testing.T) {
	i := input{actions: map[string][]action{}, targets: []target{
		{id: "left", box: Rect{W: 50, H: 30}},
		{id: "right", box: Rect{X: 50, W: 50, H: 30}},
	}}
	i.button(10, 12, true)
	i.button(50, 12, false)
	if activated(i.actions["left"]) || activated(i.actions["right"]) || i.capture != "" {
		t.Fatal("drag across shared edge must cancel activation")
	}
	i.button(60, 12, true)
	i.button(60, 12, false)
	if !activated(i.actions["right"]) || i.focus != "right" {
		t.Fatal("quick click lost")
	}
}

func TestTabWrap(t *testing.T) {
	i := input{targets: []target{{id: "one"}, {id: "two"}}}
	i.tab(true)
	if i.focus != "two" {
		t.Fatal(i.focus)
	}
	i.tab(false)
	if i.focus != "one" {
		t.Fatal(i.focus)
	}
}

func TestNestedRowResumesBelowTallestColumn(t *testing.T) {
	u := UI{Theme: Dark(), w: 108}
	var a, b Rect
	u.Row(func() { a = u.next(20); u.next(20) }, func() { u.Row(func() { b = u.next(8) }) })
	if a.W != 50 || b.X != 58 || b.W != 50 || u.y != 56 || u.w != 108 || u.x != 0 {
		t.Fatal(a, b, u.y)
	}
}
