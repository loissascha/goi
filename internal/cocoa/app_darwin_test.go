//go:build goicocoa && !sdl3

package cocoa

import (
	"context"
	"fmt"
	"image"
	"os"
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
		o := Options{Title: "Goi", Width: 320, Height: 200, FileDrops: i == 0}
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
	w.SetCursors([]CursorRect{{0, 0, 50, 20, Pointer}, {50, 0, 50, 20, Text}, {100, 0, 50, 20, ResizeHorizontal}})
	msg(w.obj, "resetCursorRects")
	for _, width := range []int{320, 400} {
		msg(w.obj, "setContentSize:", point{float64(width), 200})
		drawn := false
		closed, err := w.Step(time.Now(), nil, func(f Frame) (*image.RGBA, bool, error) {
			if int(f.Width) != width || f.Height != 200 || f.Scale < 1 {
				return nil, false, fmt.Errorf("unexpected geometry: %+v", f)
			}
			t.Logf("%g × %g points at %g×", f.Width, f.Height, f.Scale)
			drawn = true
			return image.NewRGBA(image.Rect(0, 0, int(f.Width*f.Scale), int(f.Height*f.Scale))), false, nil
		})
		if err != nil {
			return err
		}
		if closed || !drawn || msg(w.view, "image") == 0 {
			return fmt.Errorf("missing frame")
		}
	}
	msg(w.obj, "performClose:", 0)
	closed, err := w.Step(time.Now(), nil, func(Frame) (*image.RGBA, bool, error) { return nil, false, fmt.Errorf("draw after native close") })
	if !closed || err != nil {
		return fmt.Errorf("close: %v, %v", closed, err)
	}
	return nil
}
