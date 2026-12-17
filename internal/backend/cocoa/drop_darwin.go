//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/loissascha/goi/internal/fileuri"
)

// Inspect the dragging pasteboard, never the general clipboard. A single
// drag may include several files and folders, each with its own item.
func dropPaths(board id) []string {
	items := msg(board, "pasteboardItems")
	kind := str("public.file-url")
	var paths []string
	for i := range int(msg(items, "count")) {
		item := msg(items, "objectAtIndex:", i)
		if path, ok := fileuri.Path(text(msg(item, "stringForType:", kind))); ok {
			paths = append(paths, path)
		}
	}
	return paths
}

var dropViewClass = sync.OnceValues(func() (id, error) {
	const copyOperation = 1
	operation := func(view id, _ objc.SEL, sender id) uintptr {
		if activeWindow == nil || activeWindow.view != view || activePanel != nil {
			return 0
		}
		return uintptr(msg(sender, "draggingSourceOperationMask")) & copyOperation
	}
	base, err := contentViewClass()
	if err != nil {
		return 0, err
	}
	c, err := objc.RegisterClass("GoiDropView", objc.Class(base), nil, nil, []objc.MethodDef{
		{Cmd: sel("draggingEntered:"), Fn: operation},
		{Cmd: sel("draggingUpdated:"), Fn: operation},
		{Cmd: sel("prepareForDragOperation:"), Fn: func(view id, cmd objc.SEL, sender id) bool {
			return operation(view, cmd, sender) != 0
		}},
		{Cmd: sel("performDragOperation:"), Fn: func(view id, cmd objc.SEL, sender id) bool {
			if operation(view, cmd, sender) == 0 {
				return false
			}
			paths := dropPaths(msg(sender, "draggingPasteboard"))
			if len(paths) == 0 {
				return false
			}
			activeWindow.events = append(activeWindow.events, Event{Paths: paths})
			return true
		}},
		{Cmd: sel("concludeDragOperation:"), Fn: func(id, objc.SEL, id) {}},
	})
	return id(c), err
})
