//go:build !android && !sdl3 && !gogpu && (goiwayland || !goix11)

package wayland

import (
	"context"
	"errors"
	"sync"
	"time"
)

var ErrNoFormat = errors.New("Wayland clipboard format unavailable")
var errBusy = errors.New("Wayland clipboard busy")

// Only the window loop touches offers, serials and pipes. Protect submission
// and the eventfd lifetime together, including during window teardown.
var session struct {
	sync.Mutex
	source *appSource
}

type clipboardResult struct {
	data []byte
	err  error
}
type clipboardRequest struct {
	ctx   context.Context
	mime  string
	write bool
	data  []byte
	limit int
	reply chan clipboardResult
}

func (s *appSource) attachClipboard() func() {
	s.requests = make(chan clipboardRequest, 1)
	session.Lock()
	session.source = s
	session.Unlock()
	return func() {
		session.Lock()
		defer session.Unlock()
		if session.source == s {
			session.source = nil
		}
		select {
		case r := <-s.requests:
			r.reply <- clipboardResult{err: ErrUnavailable}
		default:
		}
		s.c.clipboard.desktop.close()
	}
}

func Clipboard(ctx context.Context, mime string, write bool, data []byte, limit int) ([]byte, error, bool) {
	session.Lock()
	s := session.source
	if s == nil {
		session.Unlock()
		return nil, nil, false
	}
	r := clipboardRequest{ctx, mime, write, data, limit, make(chan clipboardResult, 1)}
	select {
	case s.requests <- r:
		s.wake()
	default:
		session.Unlock()
		return nil, errBusy, true
	}
	session.Unlock()
	select {
	case result := <-r.reply:
		return result.data, result.err, true
	case <-ctx.Done():
		session.Lock()
		if session.source == s {
			s.wake()
		}
		session.Unlock()
		return nil, ctx.Err(), true
	}
}

func (s *appSource) serviceClipboard() {
	b := &s.c.clipboard
	t := &b.desktop
	if t.active && t.ctx.Err() != nil {
		t.close()
	}
	select {
	case r := <-s.requests:
		if err := b.exchange(r); err != nil {
			r.reply <- clipboardResult{err: err}
		}
	default:
	}
}

func (b *clipboard) exchange(r clipboardRequest) error {
	if err := r.ctx.Err(); err != nil {
		return err
	}
	if b.device == 0 {
		return ErrUnavailable
	}
	if r.write {
		if len(r.data) > r.limit || !b.publish(r.mime, r.data) {
			return ErrUnavailable
		}
		r.reply <- clipboardResult{}
		return nil
	}
	t := &b.desktop
	if t.active {
		return errBusy
	}
	offer := b.offers[b.selection]
	var name string
	switch r.mime {
	case utf8Text:
		name = offer.text
	case "image/png":
		name = offer.png
	case "text/uri-list":
		name = offer.files
		if name == "" {
			name = offer.gnome
		}
	}
	if name == "" {
		return ErrNoFormat
	}
	b.startReceive(t, b.selection, name)
	if !t.active {
		return ErrUnavailable
	}
	t.limit, t.ctx = r.limit, r.ctx
	if d, ok := r.ctx.Deadline(); ok && d.Before(t.deadline) {
		t.deadline = d
	}
	t.abort = func() {
		err := r.ctx.Err()
		if err == nil {
			err = ErrUnavailable
			if !time.Now().Before(t.deadline) {
				err = context.DeadlineExceeded
			}
		}
		r.reply <- clipboardResult{err: err}
	}
	t.complete = func(data []byte) error { r.reply <- clipboardResult{data: data}; return nil }
	return nil
}
