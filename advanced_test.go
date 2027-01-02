//go:build !sdl3

package goi

import (
	"go/scanner"
	"go/token"
	"image"
	"strings"
	"testing"
)

func TestRichSelectionAndLinks(t *testing.T) {
	d := NewRichDocument(RichBlock{Anchor: "first", Heading: 1, Runs: []RichRun{{Text: "Click here", Link: "local:test"}}}, RichBlock{Cells: [][]RichRun{{{Text: "a"}}, {{Text: "b"}}}}, RichBlock{Runs: []RichRun{{Text: "שלום"}}})
	var v RichView
	var link string
	var box Rect
	h, err := NewHeadless(HeadlessOptions{}, func(u *UI) { link = u.RichText("doc", d, &v, 240); box = u.State("doc").Bounds })
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	draw := func() {
		if _, err := h.Draw(); err != nil {
			t.Fatal(err)
		}
	}
	draw()
	h.Move(box.X+12, box.Y+15)
	h.Button(true)
	h.Button(false)
	draw()
	if link != "local:test" {
		t.Fatal("missing link", link, v.Editor)
	}
	h.Press('A', ModShortcut)
	h.Press('C', ModShortcut)
	draw()
	if h.clipboard != "Click here\na\tb\nשלום" {
		t.Fatal("copy", h.clipboard, v.Editor)
	}
	if !v.Find(d, "שלום", false) || !v.Jump(d, "#first") || v.Editor.Cursor != 0 {
		t.Fatal("navigation")
	}
	h.Move(box.X+9, box.Y+14)
	h.Button(true)
	h.Move(box.X+70, box.Y+60)
	h.Button(false)
	draw()
	if !strings.Contains(v.Editor.SelectedText(d.Text()), "\n") || link != "" {
		t.Fatal("drag", v.Editor, link)
	}
}
func TestRichAccessibleOrder(t *testing.T) {
	d := NewRichDocument(RichBlock{Runs: []RichRun{{Text: "One", Link: "first"}}}, RichBlock{Runs: []RichRun{{Text: "Two", Link: "second"}}})
	var v RichView
	var link string
	r, b, draw := readerFrames(t, func(u *UI) { link = u.RichText("doc", d, &v, 200, RichOptions{Name: "Preview"}) })
	if len(b.Nodes) != 3 || b.Nodes[0].Value != "One\nTwo" || len(b.Nodes[0].Characters) == 0 || b.Nodes[1].Name != "One" || b.Nodes[2].Name != "Two" {
		t.Fatal(b.Nodes)
	}
	if !r.request(b.Nodes[2].ID, "activate") {
		t.Fatal("link unavailable")
	}
	draw()
	if link != "second" {
		t.Fatal(link)
	}
}

func TestRichLazy(t *testing.T) {
	blocks := make([]RichBlock, 10000)
	for i := range blocks {
		blocks[i].Runs = []RichRun{{Text: "A line with words"}}
	}
	blocks[9999] = RichBlock{Anchor: "end", Runs: []RichRun{{Image: "local"}}}
	d := NewRichDocument(blocks...)
	v := new(RichView)
	calls := 0
	h, err := NewHeadless(HeadlessOptions{}, func(u *UI) {
		u.RichText("doc", d, v, 200, RichOptions{Image: func(string) image.Image { calls++; return nil }})
	})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if _, err = h.Draw(); err != nil || calls != 0 || len(v.cache) > 20 {
		t.Fatal(err, calls, len(v.cache))
	}
	v.Jump(d, "end")
	if _, err = h.Draw(); err != nil || calls != 1 {
		t.Fatal(err, calls)
	}
}
func TestCodeEditor(t *testing.T) {
	c := CodeEditor{Text: "a😀\nbé\ncd", Minimap: true}
	c.Rectangle(1, 3, 1, 2)
	c.Insert("x")
	if c.Text != "ax\nbx\ncx" {
		t.Fatal(c.Text)
	}
	c.Extra = nil
	c.Editor.Select(0, len(c.Text))
	c.ToggleComment()
	c.ToggleComment()
	if c.Text != "ax\nbx\ncx" || c.ReplaceAll("x", "y") != 3 {
		t.Fatal(c.Text)
	}
	c.GoTo(2)
	c.InsertSnippet("${1:abc} $0")
	if c.Editor.SelectedText(c.Text) != "abc" {
		t.Fatal(c.Editor)
	}
	c.ToggleFold(1, 3)
	h, err := NewHeadless(HeadlessOptions{}, func(u *UI) { u.Focus("code"); u.CodeEditor("code", &c, 260) })
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	draw := func() {
		if _, err := h.Draw(); err != nil {
			t.Fatal(err)
		}
	}
	draw()
	height := c.Scroll.ContentHeight
	c.UnfoldAll()
	draw()
	if c.Scroll.ContentHeight != 3*height {
		t.Fatal(height, c.Scroll)
	}
	c.Editor.Select(0, 0)
	h.Text("{")
	draw()
	if !strings.HasPrefix(c.Text, "{}") || c.Editor.Cursor != 1 {
		t.Fatal(c.Text, c.Editor)
	}
	h.Press(KeyEnter, 0)
	draw()
	if !strings.HasPrefix(c.Text, "{\n    }") {
		t.Fatal(c.Text)
	}
	c.ReadOnly = true
	old := c.Text
	h.Text("oops")
	draw()
	if old != c.Text {
		t.Fatal(c.Text)
	}
}
func TestIncrementalGo(t *testing.T) {
	var h Highlighter
	text := "/*\nvar x\n*/\n`hello\nworld`\n" + strings.Repeat("func f() {}\n", 10000) + strings.Repeat("x", 100000)
	h.Update(text, Dark())
	if h.lines[1].in != '/' || h.lines[4].in != '`' {
		t.Fatal("multiline")
	}
	h.Update("  "+text[2:len(text)-1]+"y", Dark())
	if h.Scanned != 4 {
		t.Fatal(h.Scanned)
	}
	h.Update(h.text, Light())
	if h.Scanned != 0 {
		t.Fatal(h.Scanned)
	}
}
func BenchmarkCodeHighlight(b *testing.B) {
	for name, text := range map[string]string{"10k": strings.Repeat("func f() {}\n", 10000), "100k": strings.Repeat("a", 100000)} {
		b.Run(name, func(b *testing.B) {
			var h Highlighter
			inputs := [2]string{text + "a", text + "b"}
			theme := Dark()
			h.Update(inputs[0], theme)
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				h.Update(inputs[i&1], theme)
			}
		})
	}
}

func BenchmarkGoScanner10k(b *testing.B) {
	text := []byte(strings.Repeat("func f() {}\n", 10000))
	b.ReportAllocs()
	for b.Loop() {
		var scan scanner.Scanner
		file := token.NewFileSet().AddFile("example.go", -1, len(text))
		scan.Init(file, text, nil, scanner.ScanComments)
		for {
			_, kind, _ := scan.Scan()
			if kind == token.EOF {
				break
			}
		}
	}
}

func BenchmarkRichViewport(b *testing.B) {
	blocks := make([]RichBlock, 10000)
	for i := range blocks {
		blocks[i].Runs = []RichRun{{Text: "A visible "}, {Text: "paragraph", Bold: true}}
	}
	doc := NewRichDocument(blocks...)
	v := new(RichView)
	h, err := NewHeadless(HeadlessOptions{}, func(u *UI) { u.RichText("rich", doc, v, 440) })
	if err != nil {
		b.Fatal(err)
	}
	defer h.Close()
	if _, err = h.Draw(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err = h.Draw(); err != nil {
			b.Fatal(err)
		}
	}
}

func TestCodeMarksAndDiff(t *testing.T) {
	c := CodeEditor{Text: "package main\nfunc f() {}\n"}
	c.ToggleBookmark(1)
	c.ToggleBreakpoint(2)
	if !c.Bookmarks[1] || !c.Breakpoints[2] {
		t.Fatal("marks")
	}
	c.Completions = []Completion{{Label: "entry", Insert: "entry", Replace: &CodeRange{18, 19}}}
	if !c.AcceptCompletion(0) || c.Text != "package main\nfunc entry() {}\n" {
		t.Fatal(c.Text)
	}
	if got := strings.Join(DiffLines("one\ntwo", "one\nthree"), "\n"); got != "  one\n- two\n+ three" {
		t.Fatal(got)
	}
}

func TestSingleLineReflowNewline(t *testing.T) {
	c := CodeEditor{Text: strings.Repeat("x", 100000)}
	c.Editor.Select(50000, 50000)
	h, err := NewHeadless(HeadlessOptions{}, func(u *UI) { u.Focus("source"); u.CodeEditor("source", &c, 240) })
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	draw := func() {
		if _, err := h.Draw(); err != nil {
			t.Fatal(err)
		}
	}
	draw()
	height := c.Scroll.ContentHeight
	h.Text("a")
	draw()
	if c.Scroll.ContentHeight != height {
		t.Fatal("unexpected wrap")
	}
	h.Press(KeyEnter, 0)
	draw()
	if c.Scroll.ContentHeight != 2*height {
		t.Fatal("newline lost")
	}
	h.Press(KeyBackspace, 0)
	draw()
	if c.Scroll.ContentHeight != height {
		t.Fatal("line join failed")
	}
}
