//go:build goicocoa && !sdl3

package cocoa

import (
	"errors"
	"image"
	"strconv"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

type Window struct {
	Parent       string
	stopServices func()
	obj, view    id
	dragging     bool
	events       []Event
}

type Frame struct {
	Width, Height, Scale           float64
	Focused, Maximized, Fullscreen bool
	Events                         []Event
}

type Options struct {
	Title                                                   string
	Width, Height, MinWidth, MinHeight, MaxWidth, MaxHeight int
	Fixed, Maximized, Fullscreen, FileDrops                 bool
}

var activeWindow *Window
var windowSerial uint64

func Open(o Options) (*Window, error) {
	if err := Start(); err != nil {
		return nil, err
	}
	defer pool()()
	style := 1 | 2 | 4 // titled, closable, miniaturizable
	if !o.Fixed {
		style |= 8
	}
	bounds := rect{W: float64(o.Width), H: float64(o.Height)}
	obj := msg(msg(class("NSWindow"), "alloc"), "initWithContentRect:styleMask:backing:defer:", bounds, style, 2, false)
	if obj == 0 {
		return nil, errors.New("goicocoa: cannot create NSWindow")
	}
	msg(obj, "setReleasedWhenClosed:", false)
	msg(obj, "setAcceptsMouseMovedEvents:", true)
	msg(obj, "setContentMinSize:", point{float64(o.MinWidth), float64(o.MinHeight)})
	maxW, maxH := o.MaxWidth, o.MaxHeight
	if maxW != 0 || maxH != 0 {
		if maxW == 0 {
			maxW = 1 << 30
		}
		if maxH == 0 {
			maxH = 1 << 30
		}
		msg(obj, "setContentMaxSize:", point{float64(maxW), float64(maxH)})
	}
	viewClass := class("NSImageView")
	if o.FileDrops {
		var err error
		viewClass, err = dropViewClass()
		if err != nil {
			msg(obj, "release")
			return nil, err
		}
	}
	view := msg(msg(viewClass, "alloc"), "initWithFrame:", bounds)
	msg(view, "setImageScaling:", 1) // stretch the previous frame during live resize
	msg(obj, "setContentView:", view)
	msg(view, "release")
	windowSerial++
	w := &Window{obj: obj, view: view, Parent: "cocoa:" + strconv.FormatUint(windowSerial, 10), stopServices: StartServices()}
	activeWindow = w
	msg(view, "unregisterDraggedTypes")
	if o.FileDrops {
		msg(view, "registerForDraggedTypes:", msg(class("NSArray"), "arrayWithObject:", str("public.file-url")))
	}
	w.Title(o.Title)
	msg(obj, "center")
	msg(obj, "makeKeyAndOrderFront:", 0)
	msg(app, "activateIgnoringOtherApps:", true)
	if o.Maximized {
		w.Maximize()
	}
	if o.Fullscreen {
		w.Fullscreen(true)
	}
	return w, nil
}

func (w *Window) Close() {
	defer pool()()
	cancelPanel()
	activeWindow = nil
	w.stopServices()
	msg(w.obj, "close")
	msg(w.obj, "release")
}

func (w *Window) Title(s string) error { msg(w.obj, "setTitle:", str(s)); return nil }
func (w *Window) Minimize() error      { msg(w.obj, "miniaturize:", 0); return nil }
func (w *Window) Maximize() error {
	if !flag(w.obj, "isZoomed") {
		msg(w.obj, "zoom:", 0)
	}
	return nil
}
func (w *Window) Restore() error {
	if flag(w.obj, "isZoomed") {
		msg(w.obj, "zoom:", 0)
	}
	return nil
}
func (w *Window) fullscreen() bool { return msg(w.obj, "styleMask")&(1<<14) != 0 }
func (w *Window) Fullscreen(on bool) error {
	if on != w.fullscreen() {
		msg(w.obj, "toggleFullScreen:", 0)
	}
	return nil
}

// Step scopes autoreleased native objects to one event batch and frame.
func (w *Window) Step(deadline time.Time, dispatch func() bool, draw func(Frame) (*image.RGBA, bool, error)) (bool, error) {
	defer pool()()
	if flag(w.obj, "isMiniaturized") {
		deadline = time.Time{}
	}
	pump(w, deadline)
	if dispatch != nil && dispatch() {
		return true, nil
	}
	if flag(w.obj, "isMiniaturized") {
		return false, nil
	}
	if !flag(w.obj, "isVisible") {
		return true, nil
	}
	b := objc.Send[rect](w.view, sel("bounds"))
	if b.W < 1 || b.H < 1 {
		return false, nil
	}
	f := Frame{Width: b.W, Height: b.H, Scale: objc.Send[float64](w.obj, sel("backingScaleFactor")),
		Focused: flag(w.obj, "isKeyWindow"), Maximized: flag(w.obj, "isZoomed"), Fullscreen: w.fullscreen(), Events: w.events}
	pixels, closed, err := draw(f)
	clear(w.events)
	w.events = w.events[:0]
	if pixels != nil && !closed && err == nil {
		img := bitmap(pixels, point{b.W, b.H})
		if img == 0 {
			return true, errors.New("goicocoa: bitmap allocation failed")
		}
		msg(w.view, "setImage:", img)
		msg(img, "release")
		msg(w.obj, "displayIfNeeded")
	}
	return closed, err
}

// AppKit can retain the displayed frame after Go starts writing the next
// one. Copy premultiplied RGBA into storage owned by NSBitmapImageRep.
func bitmap(src *image.RGBA, size point) id {
	width, height := src.Rect.Dx(), src.Rect.Dy()
	rep := msg(msg(class("NSBitmapImageRep"), "alloc"), "initWithBitmapDataPlanes:pixelsWide:pixelsHigh:bitsPerSample:samplesPerPixel:hasAlpha:isPlanar:colorSpaceName:bytesPerRow:bitsPerPixel:",
		0, width, height, 8, 4, true, false, str("NSDeviceRGBColorSpace"), width*4, 32)
	if rep == 0 {
		return 0
	}
	defer msg(rep, "release")
	data := objc.Send[*byte](rep, sel("bitmapData"))
	if data == nil {
		return 0
	}
	copy(unsafe.Slice(data, width*height*4), src.Pix)
	img := msg(msg(class("NSImage"), "alloc"), "initWithSize:", size)
	msg(img, "addRepresentation:", rep)
	return img
}
