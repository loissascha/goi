//go:build (linux || darwin) && !android && !ios && !sdl3

package chromium

import (
	"os"
	"testing"
	"time"
)

func TestLocalPage(t *testing.T) {
	if os.Getenv("GOI_TEST_CHROMIUM") == "" {
		t.Skip("set GOI_TEST_CHROMIUM=1 to run an installed browser")
	}
	wake := make(chan struct{}, 1)
	b, err := Start(func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	b.Submit(Call{"Emulation.setDeviceMetricsOverride", Params{"width": 320, "height": 240, "deviceScaleFactor": 1, "mobile": false}},
		Call{"Page.navigate", Params{"url": "data:text/html,<title>Ready</title><body style='background:red'>Test"}})
	deadline := time.After(15 * time.Second)
	sent := false
	for {
		s, img := b.Snapshot()
		if s.Err != nil {
			t.Fatal(s.Err)
		}
		if img != nil && img.Bounds().Dx() == 320 {
			r, g, _, _ := img.At(100, 100).RGBA()
			if r > 50000 && g < 5000 && s.Title == "Ready" && !sent {
				b.Submit(Call{"Runtime.evaluate", Params{"expression": "document.title='Updated'"}})
				sent = true
			}
			if sent && s.Title == "Updated" {
				return
			}
		}
		select {
		case <-deadline:
			if img != nil {
				t.Log(img.Bounds())
			}
			t.Fatalf("local page timed out: %+v", s)
		case <-wake:
		}
	}
}
