package icons

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/icons/lucide"
)

type countedFS struct {
	fs.FS
	opens atomic.Int32
}

func (c *countedFS) Open(name string) (fs.File, error) {
	if filepath.Ext(name) == ".svg" {
		c.opens.Add(1)
	}
	return c.FS.Open(name)
}

func TestCollectionFS(t *testing.T) {
	files := &countedFS{FS: fstest.MapFS{
		"set/drawing/brush.svg":   {Data: []byte(sampleSVG)},
		"set/eraser-symbolic.svg": {Data: []byte(sampleSVG)},
		"set/license.txt":         {Data: []byte("license")},
		"outside.svg":             {Data: []byte(sampleSVG)},
	}}
	set, err := FromFS(files, "set")
	if err != nil {
		t.Fatal(err)
	}
	if got := set.Names(); !slices.Equal(got, []Name{"brush", "eraser-symbolic"}) {
		t.Fatal(got)
	}
	if files.opens.Load() != 0 {
		t.Fatal("eager icon decode")
	}
	q := Request{Name: "brush", Size: 16, Scale: 2}
	if v := set.Preview(q, goi.Waker{}); !v.Pending || v.Icon == nil {
		t.Fatal(v)
	}
	deadline := time.Now().Add(time.Second)
	for set.Preview(q, goi.Waker{}).Pending {
		if time.Now().After(deadline) {
			t.Fatal("preview stuck")
		}
		time.Sleep(time.Millisecond)
	}
	if v := set.Resolve(q); v.Source != "set" || v.Icon != set.Lookup("brush", 32) || files.opens.Load() != 1 {
		t.Fatal(v, files.opens.Load())
	}
	if set.Lookup("eraser", 24) != set.Lookup("eraser-symbolic", 24) {
		t.Fatal("symbolic alias")
	}
	for _, name := range []Name{"outside", "../outside", "drawing/brush", "nope"} {
		if set.Lookup(name, 32) != lucide.File {
			t.Fatal(name)
		}
	}
}

func TestCollectionErrors(t *testing.T) {
	files := fstest.MapFS{
		"dup/a/icon.svg": {}, "dup/b/icon.png": {},
		"empty/readme":        {},
		"invalid/index.theme": {Data: []byte("invalid")},
		"invalid/icon.svg":    {},
		"escape/index.theme":  {Data: []byte("[Icon Theme]\nDirectories=../dup\n[../dup]\nSize=32")},
	}
	for _, root := range []string{"dup", "invalid", "empty", "missing", "../dup", "escape", "dup/a/icon.svg"} {
		if _, err := FromFS(files, root); err == nil {
			t.Fatal(root)
		}
	}
}

func TestCollectionIndexed(t *testing.T) {
	dir := filepath.Join(fixture(t), "A")
	set, err := FromDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n := set.Names(); !slices.Equal(n, []Name{"edit-find-symbolic", "folder"}) {
		t.Fatal(n)
	}
	if set.Lookup(Folder, 16) == set.Lookup(Folder, 32) {
		t.Fatal("variants")
	}
	if v := set.Resolve(Request{Name: Folder, Size: 32}); v.Source != "A" {
		t.Fatal(v)
	}
	if v := set.Resolve(Request{Name: PDF}); v.Source != "lucide" {
		t.Fatal("implicit host or sibling lookup", v)
	}
}

func TestCollectionChain(t *testing.T) {
	entries := map[Name]*goi.Icon{"brush": lucide.Edit, Save: lucide.Plus, "application-pdf": lucide.Copy}
	custom := NewSet(entries)
	delete(entries, "brush")
	if v := custom.Preview(Request{Name: "brush"}, goi.Waker{}); v.Pending || v.Icon != lucide.Edit {
		t.Fatal(v)
	}
	if custom.FileType("application/pdf", 24) != lucide.Copy {
		t.Fatal("mime")
	}
	dir := t.TempDir()
	write(t, filepath.Join(dir, "bad.svg"), "bad")
	first, err := FromDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	set := Chain(first, Chain(nil, custom, Lucide()))
	if set.Lookup("brush", 24) != lucide.Edit || set.Lookup(Save, 24) != lucide.Plus || set.Lookup(Trash, 24) != lucide.Trash {
		t.Fatal("chain fallback")
	}
	if Chain(Lucide(), custom).Lookup("brush", 24) != lucide.Edit || Chain(Lucide(), custom).Lookup(Save, 24) != lucide.Save {
		t.Fatal("explicit lucide order")
	}
	if !slices.Contains(set.Names(), "brush") {
		t.Fatal("missing chain member")
	}
	file := filepath.Join(dir, "brush.svg")
	write(t, file, sampleSVG)
	first.Reload()
	if set.Lookup("brush", 24) == lucide.Edit {
		t.Fatal("stale chain cache")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	set.Reload()
	if set.Lookup("brush", 24) != lucide.Edit {
		t.Fatal("stale member cache")
	}
}

func BenchmarkCollection(b *testing.B) {
	files := fstest.MapFS{}
	for i := range 1000 {
		files[fmt.Sprintf("tools/icon-%d.svg", i)] = &fstest.MapFile{Data: []byte(sampleSVG)}
	}
	set, err := FromFS(files, "tools")
	if err != nil {
		b.Fatal(err)
	}
	chain := Chain(Lucide(), set)
	q := Request{Name: "icon-12", Size: 32}
	chain.Resolve(q)
	b.Run("Index1000", func(b *testing.B) {
		for b.Loop() {
			FromFS(files, "tools")
		}
	})
	b.Run("Names1000", func(b *testing.B) {
		for b.Loop() {
			set.Names()
		}
	})
	b.Run("Preview", func(b *testing.B) {
		for b.Loop() {
			set.Preview(q, goi.Waker{})
		}
	})
	b.Run("Chain", func(b *testing.B) {
		for b.Loop() {
			chain.Preview(q, goi.Waker{})
		}
	})
}
