// Command ide demonstrates a disposable, single-document Go workspace.
package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/loissascha/goi"
	"github.com/loissascha/goi/lsp"
	"log"
	"strconv"
	"strings"
)

const initial = `package main

import "fmt"

func greet(name string) string {
    return "Hello, " + name
}

func main() {
    fmt.Println(greet("world"))
}
`

type app struct {
	serial                                                 int
	uri                                                    string
	names                                                  []string
	editor                                                 goi.CodeEditor
	dock                                                   goi.Dock
	jobs                                                   chan request
	results                                                chan response
	done                                                   chan struct{}
	version                                                int
	previous, query, replacement, line, name, status, diff string
	showDiff                                               bool
	edits                                                  []lsp.TextEdit
	locations                                              []lsp.Location
}

func newApp() *app {
	a := &app{version: 1, previous: initial, query: "greet", replacement: "welcome", line: "5", name: "welcome", status: "Start with -gopls gopls for language tools.", results: make(chan response, 16), done: make(chan struct{})}
	a.editor.Text = initial
	a.editor.Minimap = true
	a.editor.Find("greet", false)
	return a
}
func (a *app) request(method string) {
	if a.jobs == nil {
		return
	}
	a.serial++
	q := request{a.serial, method, a.editor.Text, a.name, a.editor.Editor.Cursor, a.version}
	if l, h := a.editor.Editor.Selection(); l < h {
		q.cursor = l
	}
	select {
	case a.jobs <- q:
	default:
		select {
		case <-a.jobs:
		default:
		}
		a.jobs <- q
	}
	if method != "" {
		a.status = method + "…"
	}
}
func (a *app) receive(r response) {
	if r.version != 0 && a.version != r.version || r.serial != 0 && r.serial != a.serial {
		return
	}
	if r.diagnostics != nil {
		a.editor.Diagnostics = r.diagnostics
		return
	}
	a.status = r.message
	a.edits = r.edits
	a.locations = r.locations
	a.uri, a.names = r.uri, r.names
	a.editor.Completions = r.choices
	if len(a.edits) > 0 {
		a.status = fmt.Sprintf("%d edits ready — Apply to buffer\n", len(a.edits)) + strings.TrimSuffix(a.status, ": no results")
	}
	if len(a.locations) > 0 {
		a.status = fmt.Sprintf("%d locations", len(a.locations))
	}
	if len(r.choices) > 0 {
		a.status = "Choose completion"
	}
}
func (a *app) tools(u *goi.UI) {
	c := &a.editor
	u.TextField("find", "Find", &a.query)
	if u.Button("next", "Find next") {
		c.Find(a.query, false)
	}
	u.TextField("replace", "Replace with", &a.replacement)
	if u.Button("all", "Replace all") {
		c.ReplaceAll(a.query, a.replacement)
	}
	u.TextField("line", "Line", &a.line)
	if u.Button("go", "Go to line") {
		if n, err := strconv.Atoi(a.line); err == nil {
			c.GoTo(n)
		}
	}
	u.Checkbox("wrap", "Wrap", &c.Wrap)
	u.Checkbox("spaces", "Whitespace", &c.Whitespace)
	u.Checkbox("map", "Minimap", &c.Minimap)
	if u.Button("comment", "Toggle comment") {
		c.ToggleComment()
	}
	if u.Button("fold", "Fold / expand greet") {
		c.ToggleFold(5, 7)
	}
	if u.Button("rectangle", "Select column 1–4") {
		c.Rectangle(5, 7, 0, 4)
	}
	if u.Button("snippet", "Insert function") {
		c.InsertSnippet("func ${1:name}() {\n    $0\n}\n")
	}
	u.Checkbox("diff", "Show changes", &a.showDiff)
}
func (a *app) language(u *goi.UI) {
	c := &a.editor
	if a.jobs != nil {
		u.TextField("name", "Rename / symbol", &a.name)
		for _, op := range []string{"definition", "references", "rename", "formatting", "codeAction", "symbol", "hover", "completion"} {
			if u.Button(op, op) {
				a.request(op)
			}
		}
	}
	if len(a.edits) > 0 && u.Button("apply", "Apply to buffer") {
		if text, err := lsp.Apply(c.Text, a.edits); err == nil {
			c.Editor.Select(0, len(c.Text))
			c.Extra = nil
			c.Insert(text)
		} else {
			a.status = err.Error()
		}
		a.edits = nil
	}
	u.TextArea("response", "Server output", &a.status, 95, goi.TextAreaOptions{ReadOnly: true})
	for i, l := range a.locations {
		label := fmt.Sprintf("Line %d : %d", l.Range.Start.Line+1, l.Range.Start.Character+1)
		if i < len(a.names) {
			label = a.names[i] + " • " + label
		}
		if u.Button("loc"+strconv.Itoa(i), label) {
			if l.URI == a.uri {
				if at, ok := lsp.Offset(c.Text, l.Range.Start); ok {
					c.GoTo(l.Range.Start.Line + 1)
					c.Editor.Select(at, at)
				}
			}
			a.status = l.URI
		}
	}
	for i, item := range c.Completions {
		if u.Button("choice"+strconv.Itoa(i), item.Label) {
			c.AcceptCompletion(i)
			break
		}
	}
}
func (a *app) frame(u *goi.UI) {
	for len(a.results) > 0 {
		a.receive(<-a.results)
	}
	panes := []goi.DockPane{{ID: "tools", Title: "Editing", Side: goi.DockLeft, Draw: a.tools}, {ID: "language", Title: "Go tools", Side: goi.DockRight, Draw: a.language}}
	body := u.DockSpace("workspace", &a.dock, panes, u.AvailableHeight())
	c := &a.editor
	body.Label("main.go   •   Ctrl/Cmd-click adds cursors   •   Shift-click gutter for bookmarks", body.CaptionStyle())
	h := body.AvailableHeight()
	if a.showDiff {
		h *= .55
	}
	body.CodeEditor("source", c, h)
	if a.previous != c.Text {
		a.previous = c.Text
		a.version++
		a.edits = nil
		a.locations = nil
		c.Completions = nil
		c.Diagnostics = nil
		a.diff = ""
		a.request("")
	}
	if a.showDiff {
		if a.diff == "" {
			a.diff = strings.Join(goi.DiffLines(initial, c.Text), "\n")
		}
		body.TextArea("diff", "Changes", &a.diff, body.AvailableHeight(), goi.TextAreaOptions{ReadOnly: true, NoWrap: true})
	}
}
func main() {
	program := flag.String("gopls", "", "trusted gopls executable")
	frames := flag.Int("frames", 0, "close after N frames")
	renderer := flag.String("renderer", "", "renderer")
	flag.Parse()
	a := newApp()
	if *program != "" {
		ctx, cancel := context.WithCancel(context.Background())
		a.jobs = make(chan request, 1)
		go a.serve(ctx, *program)
		defer func() { cancel(); <-a.done }()
	}
	opts := goi.Options{Title: "Workbench • Goi", Width: 1270, Height: 880, Renderer: *renderer, ScreenReader: true, OnCloseRequest: func() bool { a.dock.CloseTools(); return true }}
	a.dock.Renderer = *renderer
	draw := func(u *goi.UI) {
		a.frame(u)
		if *frames > 0 {
			*frames--
			if *frames == 0 {
				a.dock.CloseTools()
				u.Close()
			}
		}
	}
	var err error
	if goi.SupportsMultiWindow {
		g := goi.NewWindowGroup()
		a.dock.Group = g
		g.Open("main", opts, draw)
		err = g.Run()
	} else {
		err = goi.Run(opts, draw)
	}
	if err != nil {
		log.Fatal(err)
	}
}
