//go:build !sdl3

package main

import (
	"github.com/loissascha/goi"
	"testing"
)

func TestNotebook(t *testing.T) {
	n := newBook()
	h, err := goi.NewHeadless(goi.HeadlessOptions{Width: 1150, Height: 800}, n.frame)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	for _, id := range []string{"Guide.md", "Journal.md", "Guide.md"} {
		n.active = id
		if _, err = h.Draw(); err != nil {
			t.Fatal(err)
		}
		if n.files[id].view.Limit == 0 {
			t.Error(id, "no scroll range")
		}
	}
}
