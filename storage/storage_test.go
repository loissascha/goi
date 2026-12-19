package storage

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
)

func TestInvalidAndCanceled(t *testing.T) {
	s := Persistent("app")
	for _, bad := range []string{"", "\xff", strings.Repeat("x", 101)} {
		if err := s.Put(t.Context(), bad, nil); !errors.Is(err, fs.ErrInvalid) {
			t.Fatal(err)
		}
		if _, err := Session(bad).Get(t.Context(), "x"); !errors.Is(err, fs.ErrInvalid) {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.Delete(ctx, "x"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
