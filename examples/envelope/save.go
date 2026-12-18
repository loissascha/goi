package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/desktop"
)

type result struct {
	path   string
	err    error
	exists bool
}
type exporter struct {
	work     sync.WaitGroup
	cancel   context.CancelFunc
	results  chan result
	pending  result
	snapshot envelope
	confirm  bool
	status   string
}

func saveFile(ctx context.Context, path string, e envelope, overwrite bool) result {
	r := result{path: path}
	if err := ctx.Err(); err != nil {
		r.err = err
		return r
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_EXCL
	if overwrite {
		flags = os.O_WRONLY | os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0644)
	if err != nil {
		r.exists = !overwrite && errors.Is(err, os.ErrExist)
		r.err = err
		return r
	}
	r.err = errors.Join(json.NewEncoder(f).Encode(e), f.Close())
	return r
}

func (s *exporter) start(ctx context.Context, u *goi.UI, overwrite bool) {
	ctx, s.cancel = context.WithCancel(desktop.WithParent(ctx, u.Window().State().DesktopParent))
	s.status = "Saving…"
	wake := u.Waker()
	results := make(chan result, 1)
	s.results = results
	e, path := s.snapshot, s.pending.path
	s.work.Go(func() {
		defer wake.RequestRedraw()
		if !overwrite {
			var err error
			path, err = desktop.SaveFileWithOptions(ctx, desktop.FileDialog{Title: "Export envelope", Filters: []desktop.FileFilter{{Name: "JSON", Extensions: []string{"json"}}}}, "envelope.json")
			if err != nil {
				results <- result{err: err}
				return
			}
			if !strings.HasSuffix(strings.ToLower(path), ".json") {
				path += ".json"
			}
		}
		results <- saveFile(ctx, path, e, overwrite)
	})
}

func (s *exporter) frame(ctx context.Context, u *goi.UI, e envelope) {
	select {
	case r := <-s.results:
		s.cancel()
		s.results = nil
		switch {
		case r.exists:
			s.pending = r
			s.confirm = true
			s.status = ""
		case errors.Is(r.err, desktop.ErrCanceled) || errors.Is(r.err, context.Canceled):
			s.status = "Canceled"
		case r.err != nil:
			s.status = r.err.Error()
		default:
			s.status = "Saved " + r.path
		}
	default:
	}
	if s.results != nil {
		if u.Button("cancel", "Cancel save") {
			s.cancel()
		}
	} else if (u.Button("save", "Save as JSON") || u.Shortcut(goi.ModShortcut, 'S')) && !s.confirm {
		s.snapshot = e
		s.start(ctx, u, false)
	}
	u.Label(s.status)
	u.Modal("replace", &s.confirm, goi.ModalOptions{}, func(m *goi.UI) {
		m.Scope("overwrite", func(form *goi.UI) {
			form.Label("Replace " + s.pending.path + "?")
			if form.Button("save", "Replace") {
				s.start(ctx, form, true)
				form.CloseModal()
			}
			if form.Button("cancel", "Cancel") {
				form.CloseModal()
			}
		})
	})
}
