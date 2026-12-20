//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

// AppKit cannot run on the testing package's worker goroutines.
var mainThread = make(chan func())

func TestMain(m *testing.M) {
	go func() { os.Exit(m.Run()) }()
	for fn := range mainThread {
		fn()
	}
}

func TestAppKit(t *testing.T) {
	if os.Getenv("GOI_TEST_COCOA") == "" {
		t.Skip("requires a logged-in macOS desktop")
	}
	result := make(chan error)
	mainThread <- func() { result <- exerciseAppKit(t) }
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

func exerciseAppKit(t *testing.T) error {
	if err := Start("Goi"); err != nil {
		return err
	}
	defer pool()()
	defer StartServices()()
	var checked bool
	tray, err := NewTray(context.Background(), "Goi", image.NewRGBA(image.Rect(0, 0, 16, 16)), nil, func(m Menu) {
		m.Add("Pages", false, false, false, nil, func(sub Menu) {
			sub.Add("Widgets", false, true, false, func(on bool) { checked = on }, nil)
		})
	})
	if err != nil {
		return err
	}
	defer tray.Close()
	menu := msg(msg(msg(tray.item, "menu"), "itemAtIndex:", 0), "submenu")
	msg(menu, "performActionForItemAtIndex:", 0)
	if !checked || msg(msg(menu, "itemAtIndex:", 0), "state") != 1 {
		return fmt.Errorf("native submenu action did not toggle")
	}
	if w, err := Open(Options{Icon: image.NewRGBA(image.Rect(0, 0, 10, 20))}); err == nil {
		w.Close()
		return fmt.Errorf("accepted a non-square Dock icon")
	}
	for i := range 2 {
		if msg(app, "activationPolicy") != accessory {
			return fmt.Errorf("windowless app still in Dock")
		}
		o := Options{Title: "Goi", Width: 320, Height: 200, FileDrops: i == 0, DisplaySync: true}
		if i == 0 {
			o.Icon = image.NewRGBA(image.Rect(3, 5, 67, 69))
		} else {
			o.DragArea = func(x, y float32) bool { return y < 40 }
		}
		w, err := Open(o)
		if err != nil {
			return err
		}
		if msg(app, "activationPolicy") != regular {
			w.Close()
			return fmt.Errorf("window opened without Dock presence")
		}
		if i == 0 {
			if size := objc.Send[point](msg(app, "applicationIconImage"), sel("size")); size != (point{64, 64}) {
				w.Close()
				return fmt.Errorf("unexpected Dock image size %+v", size)
			}
			err = exerciseDesktop(w, t.TempDir())
		} else {
			for button := range 3 {
				if !flag(msg(w.obj, "standardWindowButton:", button), "isHidden") {
					err = fmt.Errorf("native button %d overlaps client title bar", button)
				}
			}
		}
		if err == nil {
			err = exerciseWindow(t, w)
		}
		w.Close()
		if msg(app, "activationPolicy") != accessory {
			return fmt.Errorf("closing did not restore tray-only mode")
		}
		if err != nil {
			return err
		}
	}
	go Wake()
	until := msg(class("NSDate"), "dateWithTimeIntervalSinceNow:", float64(2))
	for {
		e := msg(app, "nextEventMatchingMask:untilDate:inMode:dequeue:", ^uintptr(0), until, mode, true)
		if isWake(e) {
			return nil
		}
		if e == 0 {
			return fmt.Errorf("worker did not wake AppKit")
		}
		msg(app, "sendEvent:", e)
	}
}

func exerciseWindow(t *testing.T, w *Window) error {
	if w.link != 0 {
		ticked := false
		until := time.Now().Add(time.Second)
		for !ticked && time.Now().Before(until) {
			closed, err := w.Step(time.Now(), true, nil, func(f Frame) (bool, error) { ticked = f.DisplayTick; return false, nil })
			if err != nil || closed {
				return fmt.Errorf("display link: closed=%v err=%v", closed, err)
			}
		}
		if !ticked && msg(w.obj, "occlusionState")&2 != 0 {
			return fmt.Errorf("visible window never received a display tick")
		}
		t.Logf("display tick: %v", ticked)
	}
	w.SetCursors([]CursorRect{{0, 0, 50, 20, Pointer}, {50, 0, 50, 20, Text}, {100, 0, 50, 20, ResizeHorizontal}})
	msg(w.obj, "resetCursorRects")
	for _, width := range []int{320, 400} {
		msg(w.obj, "setContentSize:", point{float64(width), 200})
		drawn := false
		closed, err := w.Step(time.Now(), false, nil, func(f Frame) (bool, error) {
			if int(f.Width) != width || f.Height != 200 || f.Scale < 1 {
				return false, fmt.Errorf("unexpected geometry: %+v", f)
			}
			t.Logf("%g × %g points at %g×", f.Width, f.Height, f.Scale)
			drawn = true
			return false, exercisePresentation(w, f)
		})
		if err != nil {
			return err
		}
		if closed || !drawn || msg(w.view, "image") == 0 {
			return fmt.Errorf("missing frame")
		}
		if w.link != 0 && !flag(w.link, "isPaused") {
			return fmt.Errorf("idle display link still active")
		}
	}
	if err := exerciseEditMenu(w); err != nil {
		return err
	}
	if err := exerciseTracking(w); err != nil {
		return err
	}
	if err := exerciseDrag(w); err != nil {
		return err
	}
	// Exercise the live-resize entry point while an outer event pump is
	// suspended. A second resize from user code must not reenter draw.
	calls := 0
	w.draw = func(f Frame) (bool, error) {
		calls++
		if !f.LiveResize || f.Width != 400 {
			return false, fmt.Errorf("wrong resize frame %+v", f)
		}
		if calls == 1 {
			w.resizeFrame()
		}
		return false, nil
	}
	w.resizeFrame()
	w.draw = nil
	if calls != 1 || w.drawErr != nil {
		return fmt.Errorf("resize: %d callbacks, %v", calls, w.drawErr)
	}
	requests := 0
	w.allowClose = func() bool {
		requests++
		return requests == 2
	}
	msg(w.obj, "performClose:", 0)
	if requests != 1 || w.closed {
		return fmt.Errorf("native close ignored veto: requests=%d closed=%v", requests, w.closed)
	}
	msg(w.obj, "performClose:", 0)
	closed, err := w.Step(time.Now(), false, nil, func(Frame) (bool, error) { return false, fmt.Errorf("draw after native close") })
	if !closed || err != nil {
		return fmt.Errorf("close: %v, %v", closed, err)
	}
	return nil
}

func exerciseTracking(w *Window) error {
	areas := msg(w.view, "trackingAreas")
	var owner id
	for i := range int(msg(areas, "count")) {
		area := msg(areas, "objectAtIndex:", i)
		if msg(area, "owner") == target {
			owner = target
			break
		}
	}
	if owner == 0 {
		return fmt.Errorf("missing pointer tracking area")
	}
	n := len(w.events)
	for i, action := range []string{"mouseEntered:", "mouseExited:"} {
		event := msg(class("NSEvent"), "enterExitEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:trackingNumber:userData:",
			8+i, point{20, 150}, 1<<17, float64(0), msg(w.obj, "windowNumber"), 0, 1, 1, 0)
		msg(owner, action, event)
	}
	got := w.events[n:]
	if len(got) != 2 || got[0].Kind != Move || got[0].X != 20 || got[0].Y != 50 || got[1].Kind != Leave || !got[0].Shift || !got[1].Shift {
		return fmt.Errorf("tracking events: %+v", got)
	}
	w.events = w.events[:n]
	return nil
}

func exerciseDrag(w *Window) error {
	n := len(w.events)
	for i, kind := range []int{Down, Drag, Drag, Up} {
		p := point{20, 140}
		if i >= 2 {
			p = point{410, -12}
		}
		e := msg(class("NSEvent"), "mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:",
			kind, p, 1<<19, float64(0), msg(w.obj, "windowNumber"), 0, i, 1, float32(0))
		if !w.input(e) || w.dragging != (kind != Up) || (w.dragEvent != 0) != (kind == Drag) {
			return fmt.Errorf("drag event %d: dragging=%v retained=%v", i, w.dragging, w.dragEvent != 0)
		}
	}
	got := w.events[n:]
	if len(got) != 4 || got[0].Y != 60 || got[3].Kind != Up || got[3].X != 410 || got[3].Y != 212 || !got[3].Option {
		return fmt.Errorf("outside release: %+v", got)
	}
	w.events = w.events[:n]
	return nil
}

func exerciseEditMenu(w *Window) error {
	// A dismissed sheet may still be resigning key status.
	msg(w.obj, "makeKeyAndOrderFront:", 0)
	until := time.Now().Add(time.Second)
	for keyWindow() != w && time.Now().Before(until) {
		pump(time.Now().Add(10 * time.Millisecond))
	}
	if keyWindow() != w {
		return fmt.Errorf("editor did not become key")
	}
	edit := msg(msg(msg(app, "mainMenu"), "itemWithTitle:", str("Edit")), "submenu")
	copyItem := msg(edit, "itemWithTitle:", str("Copy"))
	if copyItem == 0 {
		return fmt.Errorf("missing Copy menu item")
	}
	w.SetEditor(true, false)
	msg(edit, "update")
	if flag(copyItem, "isEnabled") {
		return fmt.Errorf("copy enabled without a selection")
	}
	w.SetEditor(true, true)
	msg(edit, "update")
	if !flag(copyItem, "isEnabled") {
		return fmt.Errorf("copy disabled with selection")
	}
	n := len(w.events)
	msg(edit, "performActionForItemAtIndex:", msg(edit, "indexOfItem:", copyItem))
	if len(w.events) != n+1 || w.events[n].Kind != EditMenu || w.events[n].Text != "c" {
		return fmt.Errorf("copy action not delivered: %+v", w.events[n:])
	}
	paste := msg(edit, "indexOfItemWithTitle:", str("Paste"))
	if int(paste) < 0 {
		return fmt.Errorf("missing Paste menu item")
	}
	msg(edit, "performActionForItemAtIndex:", paste)
	if len(w.events) != n+2 || !w.events[n+1].RequestsPaste() {
		return fmt.Errorf("paste action not delivered: %+v", w.events[n:])
	}
	w.events = w.events[:n]
	w.SetEditor(false, false)
	for _, k := range []struct {
		code, flags int
		want        string
	}{{51, 1 << 19, "\x7f"}, {123, 1<<20 | 1<<17, "\uf702"}, {31, 1 << 19, "ø"}} {
		// Darwin arm64 packs the trailing BOOL and unsigned short into
		// one stack slot. purego passes separate variadic words otherwise.
		args := []any{Key, point{}, k.flags, float64(0), msg(w.obj, "windowNumber"), 0, str("ø"), str("o")}
		if runtime.GOARCH == "arm64" {
			args = append(args, uintptr(k.code)<<16)
		} else {
			args = append(args, false, uint16(k.code))
		}
		e := msg(class("NSEvent"), "keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:", args...)
		if e == 0 || !w.input(e) || len(w.events) != n+1 {
			return fmt.Errorf("key %d not delivered", k.code)
		}
		got := w.events[n]
		if got.Text != k.want || got.Shift != (k.flags&(1<<17) != 0) || got.Option != (k.flags&(1<<19) != 0) || got.Command != (k.flags&(1<<20) != 0) {
			return fmt.Errorf("key %d (native %d): %+v", k.code, objc.Send[uint16](e, sel("keyCode")), got)
		}
		w.events = w.events[:n]
	}
	return nil
}

// Read the view AppKit actually drew, not just the source bitmap. This
// catches stale image caches, upside-down damage, and full-buffer copies.
func exercisePresentation(w *Window, f Frame) error {
	img := image.NewRGBA(image.Rect(0, 0, int(f.Width*f.Scale), int(f.Height*f.Scale)))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	if err := w.Present(f, img, img.Bounds()); err != nil {
		return err
	}
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{G: 255, A: 255}), image.Point{}, draw.Src)
	if err := w.Present(f, img, image.Rect(0, 0, 80, 80)); err != nil {
		return err
	}
	b := rect{W: f.Width, H: f.Height}
	rep := msg(w.view, "bitmapImageRepForCachingDisplayInRect:", b)
	msg(w.view, "cacheDisplayInRect:toBitmapImageRep:", b, rep)
	for _, p := range []struct {
		x, y    int
		channel string
	}{{20, 20, "greenComponent"}, {130, 20, "redComponent"}, {20, 130, "redComponent"}} {
		col := msg(rep, "colorAtX:y:", p.x, p.y)
		if v := objc.Send[float64](col, sel(p.channel)); v < .9 {
			return fmt.Errorf("view pixel (%d,%d) %s is %f", p.x, p.y, p.channel, v)
		}
	}
	return nil
}
