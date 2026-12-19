//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"errors"
	"image"
	"image/draw"
	"strconv"
	"time"

	"github.com/ebitengine/purego/objc"
)

type Window struct {
	HandlesCloseKey   func() bool
	paste             chan Event
	Parent            string
	stopServices      func()
	obj, view         id
	dragging          bool
	dragEvent         id
	events            []Event
	closed            bool
	quit              func()
	allowClose        func() bool
	customIcon        bool
	cursors           []CursorRect
	dragArea          func(x, y float32) bool
	draw              func(Frame) (bool, error)
	drawErr           error
	surface           surface
	link              id
	syncing, tick     bool
	editing, selected bool
}

type Frame struct {
	Width, Height, Scale           float64
	Focused, Maximized, Fullscreen bool
	Events                         []Event
	LiveResize, DisplayTick        bool
}

type Options struct {
	AppName     string
	Icon        image.Image
	Quit        func()
	AllowClose  func() bool
	DisplaySync bool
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
		stopServices: StartServices(), quit: o.Quit, allowClose: o.AllowClose, customIcon: icon != 0, dragArea: o.DragArea,
	}
	activeWindow = w
	if o.DisplaySync && objc.Send[bool](view, sel("respondsToSelector:"), sel("displayLinkWithTarget:selector:")) {
		// NSView's link automatically follows the window between screens
		// on macOS 14+. Older systems retain timer-based scheduling.
		w.link = msg(msg(view, "displayLinkWithTarget:selector:", target, sel("goiDisplayTick:")), "retain")
		msg(w.link, "setPaused:", true)
		msg(w.link, "addToRunLoop:forMode:", msg(class("NSRunLoop"), "mainRunLoop"), mode)
	}
	msg(obj, "setDelegate:", target)
	// Enter/exit, active in key window, visible rect, including drags.
	// AppKit resizes the tracking area with the view.
	area := msg(msg(class("NSTrackingArea"), "alloc"), "initWithRect:options:owner:userInfo:", rect{}, 0x01|0x20|0x200|0x400, target, 0)
	msg(view, "addTrackingArea:", area)
	msg(area, "release")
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
	if w.dragEvent != 0 {
		msg(w.dragEvent, "release")
		w.dragEvent = 0
	}
	cancelPanel()
	activeWindow = nil
	if w.link != 0 {
		msg(w.link, "invalidate")
		msg(w.link, "release")
	}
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
func (w *Window) Step(deadline time.Time, syncFrame bool, dispatch func() bool, draw func(Frame) (bool, error)) (bool, error) {
	defer pool()()
	if !w.closed && (flag(w.obj, "isMiniaturized") || flag(app, "isHidden")) {
		deadline = time.Time{}
	}
	syncFrame = syncFrame && w.link != 0 && !deadline.IsZero() && !w.closed
	if syncFrame != w.syncing {
		w.syncing, w.tick = syncFrame, false
		msg(w.link, "setPaused:", !syncFrame)
	}
	if syncFrame {
		// Occluded views can stop receiving display ticks. Keep a
		// bounded fallback for timers and application-owned work.
		deadline = deadline.Add(80 * time.Millisecond)
	}
	if !w.closed {
		w.draw = draw
		pump(w, deadline)
		w.draw = nil
	}
	if w.drawErr != nil {
		return true, w.drawErr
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
	if syncFrame && !w.tick && time.Now().Before(deadline) {
		return false, nil
	}
	return w.frame(draw, false)
}

func (w *Window) resizeFrame() {
	if w.draw == nil || w.closed || w.drawErr != nil {
		return
	}
	defer pool()()
	// A frame may itself change window state. Don't recursively enter
	// user code if that synchronously posts a second resize notification.
	draw := w.draw
	w.draw = nil
	closed, err := w.frame(draw, true)
	w.draw = draw
	w.drawErr = err
	w.closed = w.closed || closed
	if w.closed || err != nil {
		Wake()
	}
}

func (w *Window) frame(draw func(Frame) (bool, error), live bool) (bool, error) {
	b := objc.Send[rect](w.view, sel("bounds"))
	if b.W < 1 || b.H < 1 {
		return false, nil
	}
	select {
	case e := <-w.paste:
		w.paste = nil
		if e.Text != "" {
			w.events = append(w.events, e)
		}
	default:
	}
	f := Frame{Width: b.W, Height: b.H, Scale: objc.Send[float64](w.obj, sel("backingScaleFactor")), LiveResize: live, DisplayTick: w.tick,
		Focused: flag(w.obj, "isKeyWindow"), Maximized: flag(w.obj, "isZoomed"), Fullscreen: w.fullscreen(), Events: w.events}
	w.events = nil
	w.tick = false
	closed, err := draw(f)
	if len(w.events) == 0 {
		clear(f.Events)
		w.events = f.Events[:0]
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
	img, _ := bitmap(rgba, point{size, size})
	if img == 0 {
		return 0, errors.New("goicocoa: cannot create icon image")
	}
	return img, nil
}
