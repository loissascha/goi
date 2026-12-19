package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/loissascha/goi/desktop"
)

func TestSelectedFolder(t *testing.T) {
	name := filepath.Join(t.TempDir(), "example")
	if err := os.WriteFile(name, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	doc := desktop.LocalDocument(name)
	doc.RelativePath = "folder/sub/example"
	var b browser
	b.selectFiles([]desktop.Document{doc, doc, {Name: "../escape"}, {Name: "/outside"}})
	if b.root != "/folder" || len(b.entries) != 1 || !b.entries[0].Branch || len(b.picked.files) != 1 {
		t.Fatal(b)
	}
	b.open(b.entries[0].ID)
	if len(b.entries) != 1 || b.entries[0].Label != "example" {
		t.Fatal(b.entries)
	}
	b.open(b.entries[0].ID)
	if b.status == "" || b.dir != "/folder/sub" {
		t.Fatal(b.status, b.dir)
	}
}
