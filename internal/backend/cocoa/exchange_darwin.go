//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"bytes"
	"context"
	"errors"
	"runtime"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

var ErrNoFormat = errors.New("pasteboard format unavailable")

// Bound outstanding native calls: a lazy pasteboard provider may outlive
// the caller's deadline. No UI or application window is retained here.
var exchangeSlot = make(chan struct{}, 1)

func Clipboard(ctx context.Context, mime string, write bool, data []byte, limit int) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case exchangeSlot <- struct{}{}:
	}
	type result struct {
		data []byte
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		defer func() { <-exchangeSlot }()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := loadAppKit(); err != nil {
			ch <- result{err: err}
			return
		}
		defer pool()()
		board := msg(class("NSPasteboard"), "generalPasteboard")
		b, err := exchange(ctx, board, mime, write, data, limit)
		ch <- result{b, err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-ch:
		return r.data, r.err
	}
}

func exchange(ctx context.Context, board id, mime string, write bool, data []byte, limit int) ([]byte, error) {
	if board == 0 {
		return nil, errors.New("cannot open pasteboard")
	}
	var kind id
	switch mime {
	case "image/png":
		kind = str("public.png")
	case "text/plain;charset=utf-8":
		kind = str("public.utf8-plain-text")
	case "text/uri-list":
		kind = str("public.file-url")
	default:
		return nil, ErrNoFormat
	}
	if write {
		items := msg(class("NSMutableArray"), "array")
		add := func(b []byte) bool {
			item := msg(msg(class("NSPasteboardItem"), "new"), "autorelease")
			value := msg(class("NSData"), "dataWithBytes:length:", unsafe.SliceData(b), uintptr(len(b)))
			if value == 0 || !objc.Send[bool](item, sel("setData:forType:"), value, kind) {
				return false
			}
			msg(items, "addObject:", item)
			return true
		}
		if mime == "text/uri-list" {
			for line := range strings.SplitSeq(string(data), "\r\n") {
				if line != "" && !add([]byte(line)) {
					return nil, errors.New("cannot prepare file URL")
				}
			}
		} else if !add(data) {
			return nil, errors.New("cannot prepare pasteboard item")
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		msg(board, "clearContents")
		if !objc.Send[bool](board, sel("writeObjects:"), items) {
			return nil, errors.New("cannot publish pasteboard items")
		}
		return nil, nil
	}
	items := msg(board, "pasteboardItems")
	count := int(msg(items, "count"))
	if count > 65536 {
		return nil, errors.New("too many pasteboard items")
	}
	var out []byte
	for i := range count {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		item := msg(items, "objectAtIndex:", i)
		value := msg(item, "dataForType:", kind)
		if value == 0 {
			continue
		}
		size := msg(value, "length")
		if size > id(limit-len(out)) {
			return nil, errors.New("oversized pasteboard data")
		}
		b := make([]byte, int(size))
		if len(b) > 0 {
			msg(value, "getBytes:length:", unsafe.SliceData(b), size)
		}
		if mime != "text/uri-list" {
			return b, nil
		}
		if bytes.ContainsAny(b, "\r\n") || len(out)+len(b)+2 > limit {
			return nil, ErrNoFormat
		}
		out = append(out, b...)
		out = append(out, '\r', '\n')
	}
	if len(out) == 0 {
		return nil, ErrNoFormat
	}
	return out, nil
}
