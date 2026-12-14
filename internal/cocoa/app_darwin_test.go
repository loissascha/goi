//go:build goicocoa && !sdl3

package cocoa

import (
	"context"
	"fmt"
	"image"
	"os"
	"testing"
	"time"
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
	if err := Start(); err != nil {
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
	for i := range 2 {
		w, err := Open(Options{Title: "Goi", Width: 320, Height: 200, FileDrops: i == 0})
		if err != nil {
			return err
		}
		if i == 0 {
			err = exerciseDesktop(w, t.TempDir())
		}
		if err == nil {
			err = exerciseWindow(t, w)
		}
		w.Close()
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
