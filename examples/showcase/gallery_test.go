//go:build !sdl3

package main

import (
	"strings"
	"testing"

	"github.com/loissascha/goi"
)

func TestInspectSource(t *testing.T) {
	g := defaults()
	g.desktop = newDesktopDemo()
	t.Cleanup(g.desktop.close)
	win, err := goi.NewHeadless(goi.HeadlessOptions{Width: 1000, Height: 650}, g.frame)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(win.Close)
	draw := func() {
		t.Helper()
		if _, err := win.Draw(); err != nil {
			t.Fatal(err)
		}
	}
	draw()
	win.Press('i', goi.ModShortcut)
	draw()
	for _, item := range []struct{ id, scope, file, call string }{
		{"title", "form", "main.go", `TextField("title"`},
		{"position", "", "canvas.go", `Widget("position"`},
	} {
		var scope []string
		if item.scope != "" {
			scope = []string{item.scope}
		}
		if err := win.Click(item.id, scope...); err != nil {
			t.Fatal(err)
		}
		draw()
		win.Press('u', goi.ModShortcut)
		draw()
		start, end := g.source.editor.Selection()
		if !g.source.open || g.source.file != item.file || !strings.Contains(g.source.text[start:end], item.call) {
			t.Fatalf("inspector %+v opened %s: %q", g.inspector, g.source.file, g.source.text[start:end])
		}
		win.Press(goi.KeyEscape, 0)
		draw()
		if g.source.open {
			t.Fatal("failed to dismiss source")
		}
	}
}
