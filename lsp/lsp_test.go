package lsp

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestUTF16(t *testing.T) {
	s := "a😀字\r\né\n"
	for i, p := range map[int]Position{0: {}, 1: {0, 1}, 5: {0, 3}, 8: {0, 4}, 10: {1, 0}, 12: {1, 1}, 13: {2, 0}} {
		j, ok := Offset(s, p)
		if !ok || j != i || At(s, i) != p {
			t.Fatal(i, p, j, At(s, i))
		}
	}
	if _, ok := Offset(s, Position{0, 2}); ok {
		t.Fatal("split surrogate")
	}
	edit := TextEdit{Range{Position{0, 1}, Position{0, 3}}, "x"}
	if got, err := Apply(s, []TextEdit{edit}); err != nil || got != "ax字\r\né\n" {
		t.Fatal(got, err)
	}
	if _, err := Apply(s, []TextEdit{edit, edit}); err == nil {
		t.Fatal("overlap")
	}
	if (Snapshot{"file", 1}).Current(Snapshot{"file", 2}) {
		t.Fatal("stale")
	}
}

type output struct {
	strings.Builder
	once    sync.Once
	started chan struct{}
}

func (o *output) Write(p []byte) (int, error) {
	o.once.Do(func() { close(o.started) })
	return o.Builder.Write(p)
}
func (o *output) Close() error { return nil }
func TestCancel(t *testing.T) {
	w := &output{started: make(chan struct{})}
	c := Client{writer: w, pending: map[string]chan Message{}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	go func() { <-w.started; cancel() }()
	if err := c.Call(ctx, "slow", nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if !strings.Contains(w.String(), "$/cancelRequest") || len(c.pending) != 0 {
		t.Fatal(w.String())
	}
	var _ io.WriteCloser = w
}
