//go:build !ios && !sdl3

package cocoa

import (
	"fmt"
	"image"
	"os"
	"testing"
	"time"

	"github.com/loissascha/goi/internal/webhost"
)

func TestCocoaWebView(t *testing.T) {
	if os.Getenv("GOI_TEST_COCOA") == "" {
		t.Skip("requires a logged-in macOS desktop")
	}
	result := make(chan error)
	mainThread <- func() { result <- exerciseBrowser() }
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

func exerciseBrowser() error {
	w, err := Open(Options{Title: "Goi WebView test", Width: 480, Height: 320})
	if err != nil {
		return err
	}
	defer w.Close()
	defer pool()()
	b, err := w.NewBrowser()
	if err != nil {
		return err
	}
	defer b.Close()
	f := webhost.Frame{Commands: []webhost.Command{{Kind: "html", Data: `<title>Ready</title><body style="margin:0"><button style="width:100%;height:100%" onclick="document.title='Clicked'">Test</button>`}}}
	var state webhost.State
	sent := false
	until := time.Now().Add(8 * time.Second)
	for time.Now().Before(until) {
		done, err := w.Step(time.Now().Add(20*time.Millisecond), false, nil, func(frame Frame) (bool, error) {
			w.BeginVideoFrame(frame, 0)
			defer w.EndVideoFrame()
			f.Box = image.Rect(0, 0, int(frame.Width*frame.Scale), int(frame.Height*frame.Scale))
			f.Clip = f.Box.Inset(20)
			state = b.Update(f)
			f.Commands = nil
			if state.Err != nil {
				return true, state.Err
			}
			if !sent && state.Title == "Ready" && !state.Loading {
				sent = true
				for _, kind := range []int{Down, Up} {
					event := msg(class("NSEvent"), "mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:",
						kind, point{100, 100}, 0, float64(0), msg(w.obj, "windowNumber"), 0, kind, 1, float32(0))
					msg(app, "postEvent:atStart:", event, false)
				}
			}
			return state.Title == "Clicked", nil
		})
		if err != nil {
			return err
		}
		if done {
			break
		}
	}
	if state.Title != "Clicked" {
		return fmt.Errorf("native click did not reach page: %+v", state)
	}
	b.Hide()
	if !flag(b.mask, "isHidden") {
		return fmt.Errorf("browser still visible")
	}
	return nil
}
