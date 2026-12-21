package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalDocument(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a file.txt")
	d := LocalDocument(path)
	if d.Name != "a file.txt" {
		t.Fatal(d.Name)
	}
	if err := os.WriteFile(path, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	if info, err := d.Stat(); err != nil || info.Size() != 5 || info.Name() != d.Name || info.IsDir() {
		t.Fatal(info, err)
	}
	if b, err := d.ReadAll(t.Context(), 5); err != nil || string(b) != "hello" {
		t.Fatal(string(b), err)
	}
	if _, err := d.ReadAll(t.Context(), 4); !errors.Is(err, errTooLarge) {
		t.Fatal(err)
	}
	if _, err := LocalDocument(dir).ReadAll(t.Context(), 10); err == nil {
		t.Fatal("read a directory")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.ReadAll(ctx, 5); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := OpenDocuments(ctx, FileDialog{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := SaveDocument(t.Context(), FileDialog{}, "../bad", nil); err == nil {
		t.Fatal("accepted path")
	}
}

func TestShareDocument(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := ShareDocument(ctx, "export.png", nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, name := range []string{"", ".", "..", "../art", "folder/art", `folder\art`, "a\x00b", "\xff"} {
		if err := ShareDocument(t.Context(), name, nil); !errors.Is(err, errDocumentName) {
			t.Fatalf("share %q: %v", name, err)
		}
		if err := SaveDocument(t.Context(), FileDialog{}, name, nil); !errors.Is(err, errDocumentName) {
			t.Fatalf("save %q: %v", name, err)
		}
	}
	if shareDocument == nil {
		if err := ShareDocument(t.Context(), "Grüße.png", nil); !errors.Is(err, ErrUnsupported) {
			t.Fatal(err)
		}
	}
}
