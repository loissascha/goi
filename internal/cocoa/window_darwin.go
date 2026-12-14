//go:build goicocoa && !sdl3

package cocoa

import (
	"errors"
	"image"
	"image/draw"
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
	closed       bool
	quit         func()
	customIcon   bool
	cursors      []CursorRect
	dragArea     func(x, y float32) bool
}

type Frame struct {
	Width, Height, Scale           float64
	Focused, Maximized, Fullscreen bool
	Events                         []Event
}

type Options struct {
	AppName string
	Icon    image.Image
	Quit    func()
	// DragArea is set only for a Goi-drawn title bar. Coordinates are
	// top-left points in the full window, including the bar.
	DragArea                                                func(x, y float32) bool
	Title                                                   string
	Width, Height, MinWidth, MinHeight, MaxWidth, MaxHeight int
	Fixed, Maximized, Fullscreen, FileDrops                 bool
}

var activeWindow *Window
var windowSerial uint64

func Open(o Options) (*Window, error) {
	if err := Start(o.AppName); err != nil {
		return nil, err
	}
	defer pool()()
	var icon id
	if o.Icon != nil {
		var err error
		icon, err = iconImage(o.Icon, 0)
		if err != nil {
			return nil, err
		}
		defer msg(icon, "release")
	}
	viewType := contentViewClass
	if o.FileDrops {
		viewType = dropViewClass
	}
	viewClass, err := viewType()
	if err != nil {
		return nil, err
	}
	style := 1 | 2 | 4 // titled, closable, miniaturizable
	if !o.Fixed {
		style |= 8
	}
	if o.DragArea != nil {
		// Full-size content keeps native resizing, shadows and fullscreen.
		style |= 1 << 15 // NSWindowStyleMaskFullSizeContentView
	}
	bounds := rect{W: float64(o.Width), H: float64(o.Height)}
	obj := msg(msg(class("NSWindow"), "alloc"), "initWithContentRect:styleMask:backing:defer:", bounds, style, 2, false)
	if obj == 0 {
		return nil, errors.New("goicocoa: cannot create NSWindow")
	}
	msg(obj, "setReleasedWhenClosed:", false)
	msg(obj, "setAcceptsMouseMovedEvents:", true)
	if o.DragArea != nil {
		msg(obj, "setTitleVisibility:", 1) // NSWindowTitleHidden
		msg(obj, "setTitlebarAppearsTransparent:", true)
		for button := range 3 {
			msg(msg(obj, "standardWindowButton:", button), "setHidden:", true)
		}
	}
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
	view := msg(msg(viewClass, "alloc"), "initWithFrame:", bounds)
	msg(view, "setImageScaling:", 1) // stretch the previous frame during live resize
	msg(obj, "setContentView:", view)
	msg(view, "release")
	// Promote only after all fallible setup. The policy follows the lifetime
	// of the window, not focus, miniaturization, or application hiding.
	if !objc.Send[bool](app, sel("setActivationPolicy:"), regular) {
		msg(obj, "release")
		return nil, errors.New("goicocoa: could not activate the application in the Dock")
	}
	if icon != 0 {
		msg(app, "setApplicationIconImage:", icon)
	}
	installMenu(o.AppName)
	windowSerial++
	w := &Window{
		obj: obj, view: view, Parent: "cocoa:" + strconv.FormatUint(windowSerial, 10),
		stopServices: StartServices(), quit: o.Quit, customIcon: icon != 0, dragArea: o.DragArea,
	}
	activeWindow = w
	msg(obj, "setDelegate:", target)
	msg(view, "unregisterDraggedTypes")
	if o.FileDrops {
		msg(view, "registerForDraggedTypes:", msg(class("NSArray"), "arrayWithObject:", str("public.file-url")))
	}
	w.Title(o.Title)
	msg(obj, "center")
	if flag(app, "isHidden") {
		msg(app, "unhide:", 0)
	}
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
	msg(w.obj, "setDelegate:", 0)
	msg(w.obj, "close")
	msg(w.obj, "release")
	msg(app, "setActivationPolicy:", accessory)
	if w.customIcon {
		msg(app, "setApplicationIconImage:", 0)
	}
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
	if w.fullscreen() {
		return w.Fullscreen(false)
	}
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
	if !w.closed && (flag(w.obj, "isMiniaturized") || flag(app, "isHidden")) {
		deadline = time.Time{}
	}
	if !w.closed {
		pump(w, deadline)
	}
	if dispatch != nil && dispatch() {
		return true, nil
	}
	if w.closed {
		return true, nil
	}
	if flag(w.obj, "isMiniaturized") || flag(app, "isHidden") {
		return false, nil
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

// iconImage returns an owned NSImage. A zero point size preserves the
// supplied resolution for the Dock; menu-bar icons use a fixed point size.
func iconImage(src image.Image, size float64) (id, error) {
	b := src.Bounds()
	if b.Empty() || b.Dx() != b.Dy() || b.Dx() > 1024 {
		return 0, errors.New("goicocoa: icon must be square and 1–1024 pixels per side")
	}
	if size == 0 {
		size = float64(b.Dx())
	}
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), src, b.Min, draw.Src)
	img := bitmap(rgba, point{size, size})
	if img == 0 {
		return 0, errors.New("goicocoa: cannot create icon image")
	}
	return img, nil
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
