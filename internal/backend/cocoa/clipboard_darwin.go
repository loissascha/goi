//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"runtime"
	"time"
)

// A lazy pasteboard owner can stall an AppKit read. Bound native reads to
// one process-wide worker, even if a window closes before its read returns.
// The native call cannot be canceled; never deliver an expired result.
var readingPasteboard = make(chan struct{}, 1)

func (w *Window) Paste(target string) {
	w.readPasteboard(target, "", time.Now().Add(5*time.Second))
}

func (w *Window) readPasteboard(target, name string, deadline time.Time) {
	if w.paste != nil || w.closed {
		return
	}
	select {
	case readingPasteboard <- struct{}{}:
	default:
		return
	}
	result := make(chan Event, 1)
	w.paste = result
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer pool()()
		var board id
		if name == "" {
			board = msg(class("NSPasteboard"), "generalPasteboard")
		} else {
			board = msg(class("NSPasteboard"), "pasteboardWithName:", str(name))
		}
		value := msg(board, "stringForType:", str("public.utf8-plain-text"))
		e := Event{Kind: Paste, Target: target}
		if value != 0 && msg(value, "lengthOfBytesUsingEncoding:", 4) <= 1<<20 && time.Now().Before(deadline) {
			e.Text = text(value)
		}
		<-readingPasteboard
		result <- e
		w.RequestFrame()
	}()
}
