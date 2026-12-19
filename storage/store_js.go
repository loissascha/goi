package storage

import (
	"context"
	"encoding/base64"
	"fmt"
	"syscall/js"
)

func browserError(err *error) {
	if r := recover(); r != nil {
		if e, ok := r.(js.Error); ok {
			*err = fmt.Errorf("%w: %s", ErrUnavailable, e)
			return
		}
		panic(r)
	}
}

func (s Store) apply(ctx context.Context, op operation, key string, data []byte) (out []byte, err error) {
	defer browserError(&err)
	if s.session {
		store := js.Global().Get("Reflect").Call("get", js.Global(), "sessionStorage")
		if !store.Truthy() {
			return nil, ErrUnavailable
		}
		k := fmt.Sprintf("goi:%d:%s:%s", len(s.id), s.id, key)
		switch op {
		case get:
			v := store.Call("getItem", k)
			if v.IsNull() {
				return nil, ErrNotFound
			}
			return base64.StdEncoding.DecodeString(v.String())
		case put:
			store.Call("setItem", k, base64.StdEncoding.EncodeToString(data))
		case remove:
			store.Call("removeItem", k)
		}
		return nil, nil
	}
	// Use a method call so a SecurityError from a blocked property getter
	// is caught by syscall/js.
	idb := js.Global().Get("Reflect").Call("get", js.Global(), "indexedDB")
	if !idb.Truthy() {
		return nil, ErrUnavailable
	}
	open := idb.Call("open", "goi.storage.v1")
	var schemaErr error
	upgrade := js.FuncOf(func(js.Value, []js.Value) any {
		defer browserError(&schemaErr)
		open.Get("result").Call("createObjectStore", "entries")
		return nil
	})
	defer upgrade.Release()
	open.Set("onupgradeneeded", upgrade)
	defer open.Set("onupgradeneeded", nil)
	// Opening a database is not abortable. Finish schema creation and
	// close the handle even if cancellation arrived while waiting.
	if err = wait(context.Background(), open, "onsuccess", "onerror"); err != nil {
		return nil, err
	}
	db := open.Get("result")
	defer db.Call("close")
	if schemaErr != nil {
		return nil, schemaErr
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	mode := "readonly"
	if op != get {
		mode = "readwrite"
	}
	tx := db.Call("transaction", "entries", mode)
	store := tx.Call("objectStore", "entries")
	k := []any{s.id, key}
	var read js.Value
	switch op {
	case get:
		read = store.Call("get", k)
	case put:
		buf := js.Global().Get("Uint8Array").New(len(data))
		js.CopyBytesToJS(buf, data)
		store.Call("put", buf, k)
	case remove:
		store.Call("delete", k)
	}
	// A successful request can still abort at commit (e.g. quota exceeded).
	if err = wait(ctx, tx, "oncomplete", "onabort"); err != nil {
		return nil, err
	}
	if op == get {
		v := read.Get("result")
		if v.IsUndefined() {
			return nil, ErrNotFound
		}
		if !v.InstanceOf(js.Global().Get("Uint8Array")) {
			return nil, fmt.Errorf("storage: invalid value")
		}
		out = make([]byte, v.Length())
		js.CopyBytesToGo(out, v)
	}
	return out, nil
}

func wait(ctx context.Context, target js.Value, success, failure string) error {
	done := make(chan bool, 1)
	ok := js.FuncOf(func(js.Value, []js.Value) any { done <- true; return nil })
	fail := js.FuncOf(func(js.Value, []js.Value) any { done <- false; return nil })
	defer ok.Release()
	defer fail.Release()
	target.Set(success, ok)
	target.Set(failure, fail)
	defer target.Set(success, nil)
	defer target.Set(failure, nil)
	select {
	case <-ctx.Done():
		abort(target)
		if <-done {
			return nil
		}
		return ctx.Err()
	case committed := <-done:
		if committed {
			return nil
		}
		return fmt.Errorf("%w: %s", ErrUnavailable, js.Global().Get("String").Invoke(target.Get("error")).String())
	}
}

func abort(tx js.Value) {
	// A transaction already committing cannot be aborted.
	var ignored error
	defer browserError(&ignored)
	tx.Call("abort")
}
