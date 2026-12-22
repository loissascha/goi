//go:build cgo && !gogpu && !sdl3

// Package iosui delivers UIKit work to the main thread, including while
// that thread is waiting for a synchronous Go frame or input callback.
package iosui

// void GoiSchedule(void);
import "C"

import "context"

var Calls = make(chan func(), 1)

// Do waits for the main thread to finish f. Cancelled work still in the
// queue must never modify the pasteboard after its caller returns.
func Do(ctx context.Context, f func() error) error {
	result := make(chan error, 1)
	started := make(chan struct{})
	call := func() {
		select {
		case <-ctx.Done():
			return
		case started <- struct{}{}:
			result <- f()
		}
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case Calls <- call:
		C.GoiSchedule()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-started:
		return <-result
	}
}

//export GoiService
func GoiService() {
	select {
	case call := <-Calls:
		call()
	default: // already handled while waiting for a frame
	}
}
