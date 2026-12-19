//go:build sdl3

package sdl3

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/ebitengine/purego"
)

var ErrNoFormat = errors.New("SDL clipboard format unavailable")
var errClosed = errors.New("SDL window closed")

type request struct {
	ctx   context.Context
	mime  string
	write bool
	data  []byte
	limit int
	reply chan result
}
type result struct {
	data []byte
	err  error
}
type exchange struct {
	queue chan request
	done  chan struct{}
	get   func(string, *uintptr) *byte
	free  func(*byte)
}

var active atomic.Pointer[exchange]

// SDL clipboard access is main-thread only. The regular frame loop accepts
// at most one waiting worker per turn, with no queue retained after close.
func Clipboard(ctx context.Context, mime string, write bool, data []byte, limit int) ([]byte, error, bool) {
	e := active.Load()
	if e == nil {
		return nil, nil, false
	}
	r := request{ctx, mime, write, data, limit, make(chan result, 1)}
	select {
	case <-ctx.Done():
		return nil, ctx.Err(), true
	case <-e.done:
		return nil, errClosed, true
	case e.queue <- r:
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err(), true
	case <-e.done:
		return nil, errClosed, true
	case out := <-r.reply:
		return out.data, out.err, true
	}
}

func attach(library string) (*exchange, func()) {
	e := &exchange{queue: make(chan request), done: make(chan struct{})}
	// go-sdl3 wraps SetClipboardData but lacks GetClipboardData.
	get, free, closeLib := clipboardSymbols(library)
	if get == 0 || free == 0 {
		return nil, closeLib
	}
	purego.RegisterFunc(&e.get, get)
	purego.RegisterFunc(&e.free, free)
	active.Store(e)
	return e, func() { active.CompareAndSwap(e, nil); close(e.done); closeLib() }
}

func (e *exchange) service() {
	if e == nil {
		return
	}
	select {
	case r := <-e.queue:
		if err := r.ctx.Err(); err != nil {
			r.reply <- result{err: err}
			return
		}
		if r.write {
			r.reply <- result{err: publish(r.mime, r.data)}
			return
		}
		var n uintptr
		p := e.get(r.mime, &n)
		if p == nil {
			r.reply <- result{err: ErrNoFormat}
			return
		}
		defer e.free(p)
		if n > uintptr(r.limit) {
			r.reply <- result{err: errors.New("oversized SDL clipboard data")}
			return
		}
		r.reply <- result{data: append([]byte(nil), unsafe.Slice(p, n)...)}
	default:
	}
}

// The old offer can still be live when SDL installs its replacement.
// Reuse two permanent callback pairs and pin each snapshot until cleanup.
type slot struct {
	mu      sync.Mutex
	data    []byte
	mime    string
	pin     runtime.Pinner
	read    sdl.ClipboardDataCallback
	cleanup sdl.ClipboardCleanupCallback
}

var slots [2]slot

func (s *slot) clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pin.Unpin()
	s.data = nil
}

func publish(mime string, data []byte) error {
	if mime == "text/plain;charset=utf-8" {
		return sdl.SetClipboardText(string(data))
	}
	if len(data) == 0 {
		return ErrNoFormat
	}
	for j := range slots {
		s := &slots[j]
		s.mu.Lock()
		if s.data != nil {
			s.mu.Unlock()
			continue
		}
		if s.read == 0 {
			s.read = sdl.NewClipboardDataCallback(func(name string) []byte {
				s.mu.Lock()
				defer s.mu.Unlock()
				if name != s.mime {
					return nil
				}
				return s.data
			})
			s.cleanup = sdl.NewClipboardCleanupCallback(s.clear)
		}
		s.mime, s.data = mime, data
		s.pin.Pin(&data[0])
		s.mu.Unlock()
		err := sdl.SetClipboardData(s.read, s.cleanup, []string{mime})
		if err != nil {
			s.clear()
		}
		return err
	}
	return errors.New("SDL clipboard busy")
}
