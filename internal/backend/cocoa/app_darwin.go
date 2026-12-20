//go:build !ios && !sdl3 && !gogpu

// Package cocoa owns AppKit objects on the original process thread.
package cocoa

import (
	"errors"
	"runtime"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func init() { runtime.LockOSThread() }

type id = objc.ID
type point struct{ X, Y float64 }
type rect struct{ X, Y, W, H float64 }

// Selector names are backend constants. Avoid taking the Objective-C
// runtime's global registration lock for every draw call and input event.
var selectors sync.Map

func sel(name string) objc.SEL {
	if s, ok := selectors.Load(name); ok {
		return s.(objc.SEL)
	}
	s := objc.RegisterName(name)
	selectors.Store(name, s)
	return s
}

func class(name string) id                  { return id(objc.GetClass(name)) }
func msg(o id, name string, args ...any) id { return o.Send(sel(name), args...) }
func flag(o id, name string) bool           { return objc.Send[bool](o, sel(name)) }
func str(s string) id                       { return msg(class("NSString"), "stringWithUTF8String:", s) }
func text(o id) string {
	if o == 0 {
		return ""
	}
	return objc.Send[string](o, sel("UTF8String"))
}
func pool() func() {
	p := msg(class("NSAutoreleasePool"), "new")
	return func() { msg(p, "drain") }
}

var app, mode, wakeEvent, target id
var quitWhileWaiting func()

const (
	regular   = 0 // Dock and application switcher
	accessory = 1 // menu bar only
)

// AppKit can copy a posted event, so identify it by subtype, not address.
const wakeSubtype = 0x474f

func isWake(e id) bool { return msg(e, "type") == 15 && msg(e, "subtype") == wakeSubtype }

var loadAppKit = sync.OnceValue(func() error {
	_, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	return err
})

// Start initializes the process-wide application once, including across Run calls.
func Start(name string) error {
	if err := loadAppKit(); err != nil {
		return err
	}
	if !flag(class("NSThread"), "isMainThread") {
		return errors.New("goicocoa: call Run on the main goroutine")
	}
	defer pool()()
	if name != "" {
		msg(msg(class("NSProcessInfo"), "processInfo"), "setProcessName:", str(name))
	}
	if app != 0 {
		return nil
	}
	c, err := objc.RegisterClass("GoiActionTarget", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("cut:"), Fn: editAction},
		{Cmd: sel("copy:"), Fn: editAction},
		{Cmd: sel("paste:"), Fn: editAction},
		{Cmd: sel("selectAll:"), Fn: editAction},
		{Cmd: sel("validateMenuItem:"), Fn: validateMenuItem},
		{Cmd: sel("mouseEntered:"), Fn: trackPointer},
		{Cmd: sel("mouseExited:"), Fn: trackPointer},
		{Cmd: sel("windowDidBecomeKey:"), Fn: windowChanged},
		{Cmd: sel("windowDidResignKey:"), Fn: func(_ id, _ objc.SEL, note id) {
			if w := windows[msg(note, "object")]; w != nil {
				w.dragging = false
				if w.dragEvent != 0 {
					msg(w.dragEvent, "release")
					w.dragEvent = 0
				}
				w.paste = nil
				w.events = append(w.events, Event{Kind: Blur})
				Wake()
			}
		}},
		{Cmd: sel("goiAction:"), Fn: func(_ id, _ objc.SEL, sender id) {
			if fn := actions[sender]; fn != nil {
				fn()
			}
		}},
		{Cmd: sel("windowShouldClose:"), Fn: func(_ id, _ objc.SEL, obj id) bool {
			w := windows[obj]
			if w == nil || w.allowClose == nil || w.allowClose() {
				return true
			}
			w.RequestFrame()
			return false
		}},
		{Cmd: sel("windowWillClose:"), Fn: func(_ id, _ objc.SEL, note id) {
			if w := windows[msg(note, "object")]; w != nil {
				w.closed = true
				Wake()
			}
		}},
		// Native actions can run inside nextEventMatchingMask: without
		// returning an event. End the suspended wait to resume drawing.
		{Cmd: sel("applicationDidUnhide:"), Fn: func(id, objc.SEL, id) {
			for _, w := range windows {
				w.RequestFrame()
			}
		}},
		{Cmd: sel("windowDidDeminiaturize:"), Fn: windowChanged},
		{Cmd: sel("windowDidResize:"), Fn: func(_ id, _ objc.SEL, note id) {
			// Live resize runs a nested AppKit tracking loop, so the outer
			// event pump may not get control back until mouse-up.
			if w := windows[msg(note, "object")]; w != nil {
				if flag(w.view, "inLiveResize") {
					w.resizeFrame()
				} else {
					w.RequestFrame()
				}
			}
		}},
		{Cmd: sel("windowDidEndLiveResize:"), Fn: windowChanged},
		{Cmd: sel("windowDidChangeBackingProperties:"), Fn: windowChanged},
		{Cmd: sel("goiDisplayTick:"), Fn: func(_ id, _ objc.SEL, link id) {
			// A display link fires inside nextEventMatchingMask:. Only
			// wake the pump; never enter a widget callback recursively.
			for _, w := range windows {
				if w.link == link && w.syncing && !w.tick {
					w.tick = true
					msg(app, "postEvent:atStart:", wakeEvent, false)
					break
				}
			}
		}},
		// Dock Quit and Cmd+Q must run the same teardown as an explicit
		// App.Quit, instead of letting AppKit exit the process immediately.
		{Cmd: sel("applicationShouldTerminate:"), Fn: func(id, objc.SEL, id) uintptr {
			// Group windows all share the same application quit callback.
			for _, w := range windows {
				if w.quit != nil {
					w.quit()
				} else {
					w.closed = w.allowClose == nil || w.allowClose()
				}
				Wake()
				return 0
			}
			if quitWhileWaiting != nil {
				quitWhileWaiting()
			}
			return 0 // NSTerminateCancel; Goi unwinds its own event loop.
		}},
	})
	if err != nil {
		return err
	}
	target = msg(id(c), "new")
	app = msg(class("NSApplication"), "sharedApplication")
	msg(app, "setDelegate:", target)
	msg(app, "setActivationPolicy:", accessory)
	msg(app, "finishLaunching")
	mode = msg(str("kCFRunLoopDefaultMode"), "retain")
	// NSApplicationDefined. postEvent:atStart: is safe on worker threads.
	wakeEvent = msg(msg(class("NSEvent"), "otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:", 15, point{}, 0, float64(0), 0, 0, wakeSubtype, 0, 0), "retain")
	return nil
}

func windowChanged(_ id, _ objc.SEL, note id) {
	if w := windows[msg(note, "object")]; w != nil {
		w.RequestFrame()
	}
}

func installMenu(name string) {
	if name == "" {
		name = text(msg(msg(class("NSProcessInfo"), "processInfo"), "processName"))
	}
	bar := msg(class("NSMenu"), "new")
	defer msg(bar, "release")
	item := msg(bar, "addItemWithTitle:action:keyEquivalent:", str(name), 0, str(""))
	menu := msg(msg(class("NSMenu"), "alloc"), "initWithTitle:", str(name))
	defer msg(menu, "release")
	msg(menu, "addItemWithTitle:action:keyEquivalent:", str("Hide "+name), sel("hide:"), str("h"))
	msg(menu, "addItem:", msg(class("NSMenuItem"), "separatorItem"))
	msg(menu, "addItemWithTitle:action:keyEquivalent:", str("Quit "+name), sel("terminate:"), str("q"))
	msg(item, "setSubmenu:", menu)
	// Leave targets unset so panels and native text editors get first
	// refusal through AppKit's responder chain.
	addMenu := func(title string) id {
		item := msg(bar, "addItemWithTitle:action:keyEquivalent:", str(title), 0, str(""))
		sub := msg(msg(class("NSMenu"), "alloc"), "initWithTitle:", str(title))
		msg(item, "setSubmenu:", sub)
		msg(sub, "release")
		return sub
	}
	edit := addMenu("Edit")
	for _, entry := range editCommands {
		msg(edit, "addItemWithTitle:action:keyEquivalent:", str(entry.title), sel(entry.action), str(entry.key))
	}
	window := addMenu("Window")
	msg(window, "addItemWithTitle:action:keyEquivalent:", str("Minimize"), sel("performMiniaturize:"), str("m"))
	msg(window, "addItemWithTitle:action:keyEquivalent:", str("Zoom"), sel("performZoom:"), str(""))
	msg(window, "addItemWithTitle:action:keyEquivalent:", str("Close"), sel("performClose:"), str("w"))
	msg(app, "setMainMenu:", bar)
	msg(app, "setWindowsMenu:", window)
}

func Wake() {
	// A worker must drain the pool on the same thread that created it.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer pool()()
	msg(app, "postEvent:atStart:", wakeEvent, false)
}

func Wait(quit func()) {
	defer pool()()
	// System Quit can arrive between windows or at menu-bar-only startup.
	quitWhileWaiting = quit
	defer func() { quitWhileWaiting = nil }()
	pump(time.Time{})
}

// A zero deadline blocks until an event. Drain a bounded batch so that
// continuous pointer motion cannot starve application actions or drawing.
func pump(deadline time.Time) {
	past := msg(class("NSDate"), "distantPast")
	until := past
	if deadline.IsZero() {
		until = msg(class("NSDate"), "distantFuture")
	} else if d := time.Until(deadline); d > 0 {
		until = msg(class("NSDate"), "dateWithTimeIntervalSinceNow:", d.Seconds())
	}
	for range 64 {
		e := msg(app, "nextEventMatchingMask:untilDate:inMode:dequeue:", ^uintptr(0), until, mode, true)
		if e == 0 || isWake(e) {
			break
		}
		w := windows[msg(e, "window")]
		if w == nil || w.closed || w.blocked() || !w.input(e) {
			msg(app, "sendEvent:", e)
		}
		until = past
	}
	msg(app, "updateWindows")
	serviceRequests()
}
