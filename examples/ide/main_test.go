//go:build !sdl3

package main

import (
	"context"
	"github.com/loissascha/goi"
	"github.com/loissascha/goi/lsp"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWorkbench(t *testing.T) {
	a := newApp()
	h, err := goi.NewHeadless(goi.HeadlessOptions{Width: 1260, Height: 900}, a.frame)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	for i := range 4 {
		a.showDiff = i > 0
		a.editor.ToggleFold(5, 7)
		if _, err = h.Draw(); err != nil {
			t.Fatal(err)
		}
	}
	a.receive(response{version: 2, message: "stale"})
	if a.status == "stale" {
		t.Fatal("stale result")
	}
}
func TestGopls(t *testing.T) {
	program := os.Getenv("GOI_GOPLS")
	if program == "" {
		t.Skip("set GOI_GOPLS to trusted executable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	s, done, err := launch(ctx, program, initial, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	for _, method := range []string{"definition", "references", "rename", "symbol", "hover", "completion", "formatting", "codeAction"} {
		q := request{method: method, text: initial, cursor: strings.Index(initial, "greet"), version: 1, name: "welcome"}
		if method == "symbol" {
			q.name = "greet"
		}
		if method == "completion" {
			q.cursor = strings.Index(initial, "Println")
		}
		r, err := s.query(ctx, q)
		if err != nil {
			t.Errorf("%s: %v", method, err)
			continue
		}
		t.Log(method, r.message, len(r.locations), len(r.choices), len(r.edits))
		switch method {
		case "definition", "references", "symbol":
			if len(r.locations) == 0 {
				t.Error(method)
			}
		case "completion":
			if len(r.choices) == 0 {
				t.Error(method)
			}
		case "rename", "formatting":
			got, err := lsp.Apply(initial, r.edits)
			if err != nil || got == initial || method == "rename" && strings.Count(got, "welcome") != 2 {
				t.Error(method, err, got)
			}
		case "hover":
			if !strings.Contains(r.message, "greet") {
				t.Error(method)
			}
		}
	}
}
