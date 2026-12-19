package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/loissascha/goi"
)

func TestBrowser(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "z")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	b := browser{root: dir}
	b.open(dir)
	if len(b.entries) != 2 || b.entries[0].ID != sub {
		t.Fatal(b.entries)
	}
	b.filter = "TXT"
	b.filterItems()
	if len(b.shown) != 1 || b.shown[0].ID != path {
		t.Fatal(b.shown)
	}
	b.bookmark(&goi.CollectionDrop{IDs: []string{sub, path}})
	b.bookmarks[1].Label = "alias"
	b.bookmark(&goi.CollectionDrop{IDs: []string{path}, Target: sub, Position: goi.DropBefore})
	if len(b.bookmarks) != 2 || b.bookmarks[0].Label != "alias" || b.entries[1].Label != "a.txt" {
		t.Fatal(b.bookmarks)
	}
	b.open(path)
	if b.status == "" || b.dir != dir {
		t.Fatal("file metadata", b.status)
	}
	b.open(sub)
	if b.dir != sub || len(b.shown) != 0 {
		t.Fatal("open folder", b.status)
	}
}
