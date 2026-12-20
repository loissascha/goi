//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"slices"
	"sync"

	"github.com/ebitengine/purego/objc"
)

type Cursor uint8

const (
	Pointer Cursor = iota
	Text
	ResizeHorizontal
	Arrow
	Crosshair
	ResizeVertical
	Grab
	Grabbing
	NotAllowed
)

// CursorRect uses top-left AppKit points, independent of the backing scale.
type CursorRect struct {
	X, Y, W, H float64
	Shape      Cursor
}

func (w *Window) SetCursors(rects []CursorRect) {
	if slices.Equal(w.cursors, rects) {
		return
	}
	w.cursors = append(w.cursors[:0], rects...)
	msg(w.obj, "invalidateCursorRectsForView:", w.view)
}

var contentViewClass = sync.OnceValues(func() (id, error) {
	c, err := objc.RegisterClass("GoiContentView", objc.GetClass("NSImageView"), nil, nil, []objc.MethodDef{
		{Cmd: sel("resetCursorRects"), Fn: resetCursorRects},
		{Cmd: sel("draggingSession:sourceOperationMaskForDraggingContext:"), Fn: func(id, objc.SEL, id, uintptr) uintptr { return 1 }}, // NSDragOperationCopy
	})
	return id(c), err
})

// Let AppKit restore the arrow outside the controls and manage native
// title-bar and window-edge cursors independently of Goi's frame rate.
func resetCursorRects(view id, _ objc.SEL) {
	w := windows[msg(view, "window")]
	if w == nil || w.view != view {
		return
	}
	b := objc.Send[rect](view, sel("bounds"))
	shapes := [...]id{
		Pointer:          msg(class("NSCursor"), "pointingHandCursor"),
		Text:             msg(class("NSCursor"), "IBeamCursor"),
		ResizeHorizontal: msg(class("NSCursor"), "resizeLeftRightCursor"),
		Arrow:            msg(class("NSCursor"), "arrowCursor"),
		Crosshair:        msg(class("NSCursor"), "crosshairCursor"),
		ResizeVertical:   msg(class("NSCursor"), "resizeUpDownCursor"),
		Grab:             msg(class("NSCursor"), "openHandCursor"),
		Grabbing:         msg(class("NSCursor"), "closedHandCursor"),
		NotAllowed:       msg(class("NSCursor"), "operationNotAllowedCursor"),
	}
	for _, r := range w.cursors {
		left, top := max(0, r.X), max(0, r.Y)
		right, bottom := min(b.W, r.X+r.W), min(b.H, r.Y+r.H)
		if right > left && bottom > top {
			msg(view, "addCursorRect:cursor:", rect{left, b.H - bottom, right - left, bottom - top}, shapes[r.Shape])
		}
	}
}
