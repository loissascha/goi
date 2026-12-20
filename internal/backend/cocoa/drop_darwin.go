//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/loissascha/goi/internal/fileuri"
)

// DragFiles gives AppKit one file URL per item on its private pasteboard.
func (w *Window) DragFiles(data []byte) bool {
	if w.dragEvent == 0 || !w.dragging || w.blocked() {
		return false
	}
	defer pool()()
	items := msg(class("NSMutableArray"), "array")
	p := objc.Send[point](w.dragEvent, sel("locationInWindow"))
	for _, path := range fileuri.List(string(data)) {
		url := msg(class("NSURL"), "fileURLWithPath:", str(path))
		item := msg(msg(class("NSDraggingItem"), "alloc"), "initWithPasteboardWriter:", url)
		if item == 0 {
			return false
		}
		icon := msg(msg(class("NSWorkspace"), "sharedWorkspace"), "iconForFile:", str(path))
		msg(item, "setDraggingFrame:contents:", rect{p.X - 16, p.Y - 16, 32, 32}, icon)
		msg(items, "addObject:", item)
		msg(item, "release")
	}
	event := w.dragEvent
	w.dragEvent = 0
	defer msg(event, "release")
	if msg(items, "count") == 0 || msg(w.view, "beginDraggingSessionWithItems:event:source:", items, event, w.view) == 0 {
		return false
	}
	w.dragging = false
	return true
}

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
		w := windows[msg(view, "window")]
		if w == nil || w.view != view || w.closed || w.blocked() {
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
			w := windows[msg(view, "window")]
			w.events = append(w.events, Event{Paths: paths})
			w.RequestFrame()
			return true
		}},
		{Cmd: sel("concludeDragOperation:"), Fn: func(id, objc.SEL, id) {}},
	})
	return id(c), err
})
