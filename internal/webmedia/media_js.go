// Package webmedia shares browser MediaDevices plumbing between optional inputs.
package webmedia

import (
	"errors"
	"syscall/js"
)

func Devices() (js.Value, error) {
	n := js.Global().Get("navigator")
	if n.Truthy() && n.Get("mediaDevices").Truthy() {
		return n.Get("mediaDevices"), nil
	}
	return js.Undefined(), errors.New("media devices require a secure browser context")
}

// Await must run outside the JavaScript callback that initiated the operation.
func Await(p js.Value) (js.Value, error) {
	type result struct {
		value js.Value
		err   error
	}
	done := make(chan result, 1)
	ok := js.FuncOf(func(_ js.Value, args []js.Value) any { done <- result{value: args[0]}; return nil })
	fail := js.FuncOf(func(_ js.Value, args []js.Value) any {
		done <- result{err: errors.New(js.Global().Get("String").Invoke(args[0]).String())}
		return nil
	})
	defer ok.Release()
	defer fail.Release()
	p.Call("then", ok, fail)
	r := <-done
	return r.value, r.err
}

func Stop(stream js.Value) {
	tracks := stream.Call("getTracks")
	for i := 0; i < tracks.Length(); i++ {
		tracks.Index(i).Call("stop")
	}
}
