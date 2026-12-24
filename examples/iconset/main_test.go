package main

import (
	"testing"

	"github.com/loissascha/goi/icons"
)

func TestEmbedded(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	set, err := icons.FromFS(artwork, "tools")
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Names()) != 3 {
		t.Fatal(set.Names())
	}
	for _, name := range []icons.Name{"brush", "eraser", "layers"} {
		if got := set.Resolve(icons.Request{Name: name}); got.Source != "tools" || got.Icon == nil {
			t.Fatal(name, got)
		}
	}
}
