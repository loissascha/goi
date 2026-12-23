package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"syscall/js"
	"time"
)

type handler func([]byte) ([]byte, error)

var registry sync.Map

// Avoid repeating a blocked or timed-out startup on each queued job.
// Explicit Required calls still attempt startup, and Configure resets this.
var retryAfter atomic.Int64

func resetFallback() { retryAfter.Store(0) }

// InWorker reports whether this Go runtime is a dedicated browser worker.
// It is safe to call in an initializer before application main.
func InWorker() bool { return js.Global().Get("__goiWorkerMode").Truthy() }

func (t Task[I, O]) register() {
	h := func(data []byte) ([]byte, error) {
		var in I
		if err := decode(data, &in); err != nil {
			return nil, err
		}
		out, err := t.fn(context.Background(), in)
		if err != nil {
			return nil, err
		}
		return encode(out)
	}
	if _, loaded := registry.LoadOrStore(t.name, handler(h)); loaded {
		panic("worker: duplicate task " + t.name)
	}
}

// Use the declared type on both sides. A []byte held in an interface
// must still follow the JSON path.
func encode[T any](v T) ([]byte, error) {
	switch p := any(&v).(type) {
	case *[]byte:
		return *p, nil
	case *string:
		return []byte(*p), nil
	}
	return json.Marshal(v)
}

func decode[T any](b []byte, out *T) error {
	switch p := any(out).(type) {
	case *[]byte:
		*p = b
	case *string:
		*p = string(b)
	default:
		return json.Unmarshal(b, out)
	}
	return nil
}

func pack(b []byte) js.Value {
	if b == nil {
		return js.Null()
	}
	a := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(a, b)
	return a
}

func unpack(a js.Value) []byte {
	if a.IsNull() {
		return nil
	}
	b := make([]byte, a.Length())
	js.CopyBytesToGo(b, a)
	return b
}

func post(target js.Value, msg map[string]any, data []byte) {
	v := pack(data)
	msg["bytes"] = v
	if v.IsNull() {
		target.Call("postMessage", msg)
	} else {
		target.Call("postMessage", msg, []any{v.Get("buffer")})
	}
}

// Serve is the goi-web entry point. The builder inserts a call before
// application main. It returns immediately outside a Goi Web Worker.
func Serve() {
	g := js.Global()
	if !InWorker() {
		return
	}
	g.Set("onmessage", js.FuncOf(func(_ js.Value, args []js.Value) any {
		msg := args[0].Get("data")
		go serveJob(msg)
		return nil
	}))
	g.Call("postMessage", map[string]any{"kind": "ready"})
	select {}
}

func serveJob(msg js.Value) {
	var out []byte
	err := ErrFailed
	defer func() {
		kind, text := "ok", ""
		if err != nil {
			kind, text = "error", err.Error()
			switch {
			case errors.Is(err, ErrPanic):
				kind = "panic"
			case errors.Is(err, ErrUnknownTask):
				kind = "unknown"
			}
		}
		post(js.Global(), map[string]any{"kind": kind, "error": text}, out)
	}()
	defer recoverPanic(&err)
	h, ok := registry.Load(msg.Get("name").String())
	if !ok {
		err = ErrUnknownTask
		return
	}
	out, err = h.(handler)(unpack(msg.Get("bytes")))
}

// Each executor has at most one outstanding message. Cancellation or
// transport failure discards the entire endpoint so a late reply can
// never be mistaken for another job's result.
type executor struct {
	w       js.Value
	active  js.Value
	listen  js.Func
	replies chan js.Value
}

func (e *executor) live() bool { return e.w.Truthy() }

func (e *executor) close() {
	if e.live() {
		e.w.Set("onmessage", js.Null())
		e.w.Set("onmessageerror", js.Null())
		e.w.Set("onerror", js.Null())
		e.w.Call("terminate")
		e.active.Call("delete", e.w)
		e.listen.Release()
		*e = executor{}
	}
}

func (e *executor) start(ctx context.Context) (err error) {
	g := js.Global()
	config := g.Get("__goiWorker")
	if !config.Truthy() || !g.Get("Worker").Truthy() {
		return ErrUnavailable
	}
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("%w: %v", ErrUnavailable, v)
		}
		if err != nil {
			e.close()
		}
	}()
	e.active = config.Get("active")
	if !e.active.Truthy() {
		return ErrUnavailable
	}
	e.w = g.Get("Worker").New(config.Get("url"))
	e.active.Call("add", e.w)
	ch := make(chan js.Value, 2)
	e.replies = ch
	e.listen = js.FuncOf(func(_ js.Value, args []js.Value) any {
		event := args[0]
		msg := js.Undefined()
		if event.Get("type").String() != "message" {
			event.Call("preventDefault")
		} else {
			msg = event.Get("data")
		}
		select {
		case ch <- msg:
		default: // Do not block the JS event loop on duplicate failure events.
		}
		return nil
	})
	for _, k := range []string{"onmessage", "onmessageerror", "onerror"} {
		e.w.Set(k, e.listen)
	}
	e.w.Call("postMessage", config.Get("module"))
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	select {
	case msg := <-ch:
		if !msg.Truthy() || msg.Get("kind").String() != "ready" {
			return ErrUnavailable
		}
		return nil
	case <-timer.C:
		return fmt.Errorf("%w: startup timeout", ErrUnavailable)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (t Task[I, O]) execute(ctx context.Context, in I, e *executor, mode WebMode) (out O, err error) {
	if mode == Local {
		return t.fn(ctx, in)
	}
	if e.live() && len(e.replies) != 0 {
		// An idle worker exited between tasks.
		e.close()
	}
	if !e.live() {
		if mode == Auto && time.Now().UnixMilli() < retryAfter.Load() {
			return t.fn(ctx, in)
		}
		if err := e.start(ctx); err != nil {
			if mode == Auto && errors.Is(err, ErrUnavailable) && ctx.Err() == nil {
				retryAfter.Store(time.Now().Add(30 * time.Second).UnixMilli())
				return t.fn(ctx, in)
			}
			return out, err
		}
	}
	data, err := encode(in)
	if err != nil {
		return out, fmt.Errorf("worker: encode input: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	reply, err := e.call(ctx, t.name, data)
	if err != nil {
		return out, err
	}
	err = decode(reply, &out)
	return out, err
}

func (e *executor) call(ctx context.Context, name string, b []byte) (data []byte, err error) {
	defer func() {
		if v := recover(); v != nil {
			e.close()
			err = fmt.Errorf("%w: %v", ErrFailed, v)
		}
	}()
	post(e.w, map[string]any{"name": name}, b)
	select {
	case msg := <-e.replies:
		if msg.Truthy() {
			switch msg.Get("kind").String() {
			case "ok":
				return unpack(msg.Get("bytes")), nil
			case "error":
				return nil, errors.New(msg.Get("error").String())
			case "panic":
				return nil, fmt.Errorf("%w: %s", ErrPanic, msg.Get("error").String())
			case "unknown":
				return nil, fmt.Errorf("%w: %s", ErrUnknownTask, name)
			}
		}
		e.close()
		return nil, ErrFailed
	case <-ctx.Done():
		e.close()
		return nil, ctx.Err()
	}
}
