//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestCocoaPeers(t *testing.T) {
	if os.Getenv("GOI_TEST_COCOA") != "1" {
		t.Skip("requires a logged-in macOS desktop")
	}
	result := make(chan error)
	mainThread <- func() { result <- exercisePeers() }
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

func exercisePeers() error {
	quits := 0
	opts := Options{Title: "Editor", Width: 320, Height: 200, FileDrops: true, Quit: func() { quits++ }}
	a, err := Open(opts)
	if err != nil {
		return err
	}
	defer pool()()
	defer func() {
		if windows[a.obj] != nil {
			a.Close()
		}
	}()
	opts.Title = "Preview"
	b, err := Open(opts)
	if err != nil {
		return err
	}
	defer b.Close()
	if a.Parent == b.Parent || len(windows) != 2 {
		return fmt.Errorf("expected two independent windows")
	}
	if err := exerciseEditMenu(b); err != nil {
		return err
	}
	menu := msg(app, "windowsMenu")
	if msg(menu, "itemWithTitle:", str("Editor")) == 0 || msg(menu, "itemWithTitle:", str("Preview")) == 0 {
		return fmt.Errorf("missing peer in Window menu")
	}
	a.events, b.events = nil, nil
	if err := exerciseDrop(a); err != nil {
		return err
	}
	if len(b.events) != 0 {
		return fmt.Errorf("drop leaked to key window")
	}

	// Post to the background editor. The pump must route the whole click
	// by NSEvent.window, raise the editor and blur only the preview.
	a.events = nil
	for _, kind := range []int{Down, Up} {
		e := msg(class("NSEvent"), "mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:",
			kind, point{30, 120}, 0, float64(0), msg(a.obj, "windowNumber"), 0, kind, 1, float32(0))
		msg(app, "postEvent:atStart:", e, false)
	}
	until := time.Now().Add(time.Second)
	for time.Now().Before(until) {
		pump(time.Now().Add(10 * time.Millisecond))
		if keyWindow() == a && len(a.events) >= 2 && !a.dragging {
			break
		}
	}
	var presses, releases, blurs int
	for _, e := range a.events {
		if e.Kind == Down {
			presses++
		}
		if e.Kind == Up && e.X == 30 && e.Y == 80 {
			releases++
		}
	}
	for _, e := range b.events {
		if e.Kind == Down || e.Kind == Up {
			return fmt.Errorf("preview received editor click")
		}
		if e.Kind == Blur {
			blurs++
		}
	}
	if keyWindow() != a || presses != 1 || releases != 1 || blurs != 1 {
		return fmt.Errorf("click routing: presses=%d releases=%d blurs=%d", presses, releases, blurs)
	}
	if err := exerciseEditMenu(a); err != nil {
		return err
	}
	msg(target, "applicationShouldTerminate:", app)
	if quits != 1 {
		return fmt.Errorf("one system quit produced %d requests", quits)
	}

	// A sheet belongs to the requested parent, even if another window
	// has focus. Closing the first window must not stop shared services.
	p := &panel{ctx: context.Background(), result: make(chan panelResult, 1)}
	if err := p.begin(PanelOptions{Parent: b.Parent, Title: "Preview sheet"}); err != nil {
		return err
	}
	if a.blocked() || !b.blocked() || msg(b.obj, "attachedSheet") == 0 {
		return fmt.Errorf("sheet did not isolate its parent")
	}
	msg(a.obj, "performClose:", 0)
	if !a.closed || b.closed {
		return fmt.Errorf("native close targeted wrong window")
	}
	a.Close()
	if activePanel != p || current.Load() == nil || msg(app, "activationPolicy") != regular {
		return fmt.Errorf("peer teardown released application state")
	}
	cancelPanel()
	if err := exerciseEditMenu(b); err != nil {
		return err
	}
	return nil
}
