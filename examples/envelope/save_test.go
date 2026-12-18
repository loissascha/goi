package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestConfirmFinalPath(t *testing.T) {
	p := filepath.Join(t.TempDir(), "envelope.json")
	e := envelope{Attack: 1}
	if r := saveFile(t.Context(), p, e, false); r.err != nil {
		t.Fatal(r.err)
	}
	before, _ := os.ReadFile(p)
	e.Attack = 2
	if r := saveFile(t.Context(), p, e, false); !r.exists {
		t.Fatal("missing confirmation")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := saveFile(ctx, p, e, true); !errors.Is(r.err, context.Canceled) {
		t.Fatal(r.err)
	}
	if got, err := os.ReadFile(p); err != nil || string(got) != string(before) {
		t.Fatal("modified before approval")
	}
	if r := saveFile(t.Context(), p, e, true); r.err != nil {
		t.Fatal(r.err)
	}
	if got, err := os.ReadFile(p); err != nil || string(got) == string(before) {
		t.Fatal("replacement failed")
	}
}
