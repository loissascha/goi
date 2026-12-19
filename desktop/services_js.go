package desktop

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"syscall/js"
)

// Browser File objects do not grant absolute path access.
func pick(context.Context, FileDialog, bool, string) ([]string, error) { return nil, ErrUnsupported }
func OpenFile(context.Context, string) error                           { return ErrUnsupported }

// Some APIs throw synchronously in sandboxed frames or on mobile.
func browserError(err *error) {
	if r := recover(); r != nil {
		if e, ok := r.(js.Error); ok {
			*err = fmt.Errorf("%w: %s", ErrUnavailable, e)
			return
		}
		panic(r)
	}
}

// Race cancellation against the browser operation. Only the winning promise
// calls back into Go, so late results cannot invoke a released js.Func.
func await(ctx context.Context, p js.Value) (js.Value, error) {
	type result struct {
		value js.Value
		err   error
	}
	done := make(chan result, 1)
	var cancel js.Value
	executor := js.FuncOf(func(_ js.Value, a []js.Value) any { cancel = a[0]; return nil })
	promise := js.Global().Get("Promise")
	canceled := promise.New(executor)
	executor.Release()
	ok := js.FuncOf(func(_ js.Value, a []js.Value) any { done <- result{value: a[0]}; return nil })
	fail := js.FuncOf(func(_ js.Value, a []js.Value) any {
		message := js.Global().Get("String").Invoke(a[0]).String()
		done <- result{err: fmt.Errorf("%w: %s", ErrUnavailable, message)}
		return nil
	})
	defer ok.Release()
	defer fail.Release()
	promise.Call("race", []any{p, canceled}).Call("then", ok, fail)
	select {
	case <-ctx.Done():
		cancel.Invoke(js.Undefined())
		<-done
		return js.Undefined(), ctx.Err()
	case r := <-done:
		return r.value, r.err
	}
}

func OpenURL(ctx context.Context, raw string) (err error) {
	defer browserError(&err)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("expected an HTTP or HTTPS URL")
	}
	g := js.Global()
	if !g.Get("open").Truthy() {
		return ErrUnsupported
	}
	g.Call("open", raw, "_blank", "noopener,noreferrer")
	return nil
}

func Notify(ctx context.Context, app, title, body string) (err error) {
	defer browserError(&err)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	g := js.Global()
	n := g.Get("Notification")
	if !n.Truthy() {
		return ErrUnsupported
	}
	permission := n.Get("permission")
	if permission.String() == "default" {
		permission, err = await(ctx, n.Call("requestPermission"))
		if err != nil {
			return err
		}
	}
	if permission.String() != "granted" {
		return errors.New("notification permission denied")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if title == "" {
		title = app
	}
	options := map[string]any{"body": body}
	sw := g.Get("navigator").Get("serviceWorker")
	if sw.Truthy() && sw.Get("controller").Truthy() {
		reg, err := await(ctx, sw.Get("ready"))
		if err != nil {
			return err
		}
		if reg.Get("showNotification").Truthy() {
			_, err = await(ctx, reg.Call("showNotification", title, options))
			return err
		}
	}
	n.New(title, options)
	return nil
}

func init() { nativeClipboard = browserClipboard }

func browserClipboard(ctx context.Context, mime string, write bool, data []byte) (out []byte, err error) {
	defer browserError(&err)
	n := js.Global().Get("navigator")
	if !n.Truthy() {
		return nil, ErrUnsupported
	}
	c := n.Get("clipboard")
	if !c.Truthy() {
		return nil, ErrUnavailable
	}
	switch mime {
	case "text/plain;charset=utf-8":
		if write {
			if !c.Get("writeText").Truthy() {
				return nil, ErrUnsupported
			}
			_, err = await(ctx, c.Call("writeText", string(data)))
			return nil, err
		}
		if !c.Get("readText").Truthy() {
			return nil, ErrUnsupported
		}
		s, err := await(ctx, c.Call("readText"))
		if err != nil {
			return nil, err
		}
		text := s.String()
		if len(text) > clipboardLimit {
			return nil, errTooLarge
		}
		return []byte(text), nil
	case "image/png":
		if write {
			item := js.Global().Get("ClipboardItem")
			if !item.Truthy() || !c.Get("write").Truthy() {
				return nil, ErrUnsupported
			}
			_, err = await(ctx, c.Call("write", []any{item.New(map[string]any{mime: blob(data, mime)})}))
			return nil, err
		}
		if !c.Get("read").Truthy() {
			return nil, ErrUnsupported
		}
		items, err := await(ctx, c.Call("read"))
		if err != nil {
			return nil, err
		}
		for i := 0; i < items.Length(); i++ {
			item := items.Index(i)
			if item.Get("types").Call("includes", mime).Bool() {
				b, err := await(ctx, item.Call("getType", mime))
				if err != nil {
					return nil, err
				}
				return readBlob(ctx, b, clipboardLimit)
			}
		}
		return nil, ErrClipboardFormat
	}
	return nil, ErrUnsupported
}
