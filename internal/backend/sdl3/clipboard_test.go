//go:build sdl3

package sdl3

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestClipboardService(t *testing.T) {
	src := []byte{0, 255, 1, 128}
	freed := 0
	e := &exchange{queue: make(chan request, 1), done: make(chan struct{}),
		get: func(mime string, n *uintptr) *byte {
			if mime != "image/png" {
				return nil
			}
			*n = uintptr(len(src))
			return &src[0]
		}, free: func(*byte) { freed++ }}
	read := func(mime string, limit int) result {
		r := request{ctx: t.Context(), mime: mime, limit: limit, reply: make(chan result, 1)}
		e.queue <- r
		e.service()
		return <-r.reply
	}
	got := read("image/png", 4)
	src[1] = 0
	if got.err != nil || len(got.data) != 4 || got.data[1] != 255 || freed != 1 {
		t.Fatal(got, freed)
	}
	if read("image/png", 3).err == nil || freed != 2 {
		t.Fatal("oversized read")
	}
	if !errors.Is(read("text/uri-list", 4).err, ErrNoFormat) {
		t.Fatal("missing format")
	}
	active.Store(e)
	defer active.Store(nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err, ok := Clipboard(ctx, "image/png", false, nil, 4); !ok || !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	close(e.done)
	if _, err, ok := Clipboard(t.Context(), "image/png", false, nil, 4); !ok || !errors.Is(err, errClosed) {
		t.Fatal(err)
	}
}

func TestClipboardWakesAfterPublication(t *testing.T) {
	e := &exchange{queue: make(chan request, 1), done: make(chan struct{})}
	e.wake = func() {
		select {
		case req := <-e.queue:
			req.reply <- result{data: []byte(req.mime)}
		default:
			t.Error("wake arrived before request")
		}
	}
	active.Store(e)
	defer active.Store(nil)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	data, err, ok := Clipboard(ctx, "image/png", false, nil, 1)
	if !ok || err != nil || string(data) != "image/png" {
		t.Fatal(ok, err, string(data))
	}
}
