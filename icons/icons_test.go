package icons

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/icons/lucide"
)

func write(t testing.TB, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

const sampleSVG = `<svg viewBox="0 0 16 16"><path fill="currentColor" d="M1 1H15V15H1Z"/></svg>`

func fixture(t testing.TB) string {
	root := t.TempDir()
	write(t, filepath.Join(root, "A/index.theme"), `[Icon Theme]
Inherits=B
Directories=16,32
ScaledDirectories=16@2
[16]
Size=16
Type=Fixed
[32]
Size=32
Type=Fixed
[16@2]
Size=16
Scale=2
Type=Fixed`)
	write(t, filepath.Join(root, "B/index.theme"), `[Icon Theme]
Inherits=A
Directories=scalable
[scalable]
Size=48
Type=Scalable
MinSize=16
MaxSize=128`)
	write(t, filepath.Join(root, "A/16/folder.svg"), sampleSVG)
	write(t, filepath.Join(root, "A/16@2/edit-find-symbolic.svg"), sampleSVG)
	write(t, filepath.Join(root, "B/scalable/application-pdf.svg"), sampleSVG)
	write(t, filepath.Join(root, "A/32/folder.svg"), "invalid")
	f, err := os.Create(filepath.Join(root, "A/32/folder.png"))
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.NRGBA{R: 255, A: 255})
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return root
}

func fixtureSet(root string) *Set {
	s := &Set{load: func() *resolver { return &resolver{name: "A", disk: newDisk("A", []string{root})} }}
	s.Reload()
	return s
}

func TestTheme(t *testing.T) {
	root := fixture(t)
	s := fixtureSet(root)
	small := s.Lookup(Folder, 16)
	large := s.Resolve(Request{Name: Folder, Size: 16, Scale: 2})
	if large.Source != "A" || large.Icon != s.Lookup(Folder, 32) || large.Icon == small || small == lucide.Folder {
		t.Fatal("size/scale cache")
	}
	if v := s.Resolve(Request{Name: Search, Size: 32}); v.Source != "A" {
		t.Fatal(v)
	}
	pdf := s.Resolve(Request{MIME: "application/pdf; version=1.4"})
	if pdf.Source != "B" || pdf.Icon != s.FileType(".pdf", 24) || pdf.Icon != s.File(filepath.Join(root, "invoice.pdf"), 24) {
		t.Fatal("MIME inheritance", pdf)
	}
	if s.Lookup("../bad", 24) != lucide.File || s.Lookup(Trash, 24) != lucide.Trash {
		t.Fatal("fallback")
	}
	write(t, filepath.Join(root, "A/16/user-trash.svg"), sampleSVG)
	s.Reload()
	if s.Lookup(Trash, 24) == lucide.Trash {
		t.Fatal("stale negative cache")
	}
	for _, name := range Names() {
		if catalog[name].icon == nil {
			t.Fatal(name)
		}
	}
}

func TestPendingAndEviction(t *testing.T) {
	s := fixtureSet(fixture(t))
	q := Request{Name: Folder}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				s.Preview(q, goi.Waker{})
				s.Resolve(q)
			}
		})
	}
	wg.Wait()
	deadline := time.Now().Add(2 * time.Second)
	for s.Preview(Request{Name: Search}, goi.Waker{}).Pending {
		if time.Now().After(deadline) {
			t.Fatal("did not finish")
		}
		time.Sleep(time.Millisecond)
	}
	s = Lucide()
	for i := range 1200 {
		s.FileType(fmt.Sprintf("test/%d", i), 32)
	}
	if n := len(s.current.Load().cache.index); n != 512 {
		t.Fatal("cache size", n)
	}
}

func TestSharedFileIconBudget(t *testing.T) {
	s := fixtureSet(fixture(t))
	var first *goi.Icon
	for i := range 48 {
		v := s.Resolve(Request{Path: filepath.Join("missing", fmt.Sprintf("%d.pdf", i)), Size: 512})
		if i == 0 {
			first = v.Icon
		}
		if v.Source != "B" || v.Icon != first {
			t.Fatal("expected a shared PDF icon", v)
		}
	}
	c := &s.current.Load().cache
	if c.cost != 512*512*8 || len(c.index) != 48 {
		t.Fatal(c.cost, len(c.index))
	}
	for i := range 512 {
		s.FileType(fmt.Sprintf("test/%d", i), 32)
	}
	if len(c.refs) != 0 || c.cost != 0 {
		t.Fatal("retained evicted artwork", c.cost)
	}
}

func BenchmarkResolver(b *testing.B) {
	root := fixture(b)
	s := fixtureSet(root)
	q := Request{Name: Folder, Size: 32}
	s.Resolve(q)
	b.Run("Lookup", func(b *testing.B) {
		for b.Loop() {
			s.Lookup(Folder, 32)
		}
	})
	b.Run("Preview", func(b *testing.B) {
		for b.Loop() {
			s.Preview(q, goi.Waker{})
		}
	})
	b.Run("Cold", func(b *testing.B) {
		for b.Loop() {
			fixtureSet(root).Resolve(q)
		}
	})
	b.Run("Visible48", func(b *testing.B) {
		requests := make([]Request, 48)
		for i := range requests {
			requests[i] = Request{Path: fmt.Sprintf("entry-%d.pdf", i), Size: 32}
			s.Resolve(requests[i])
		}
		for b.Loop() {
			for _, q := range requests {
				s.Preview(q, goi.Waker{})
			}
		}
	})
}

func BenchmarkInstalled(b *testing.B) {
	name := os.Getenv("GOI_BENCH_ICONS")
	if name == "" {
		b.Skip("set GOI_BENCH_ICONS to a locally installed theme")
	}
	names := Names()
	for b.Loop() {
		s := Open(name)
		for _, n := range names {
			s.Lookup(n, 32)
		}
	}
}
