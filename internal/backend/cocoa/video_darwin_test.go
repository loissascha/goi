//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

func TestCocoaVideo(t *testing.T) {
	if os.Getenv("GOI_TEST_COCOA") == "" {
		t.Skip("requires a logged-in macOS desktop")
	}
	result := make(chan error)
	mainThread <- func() { result <- exerciseVideo() }
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

func exerciseVideo() error {
	path, err := filepath.Abs("../../../examples/video/check.mp4")
	if err != nil {
		return err
	}
	w, err := Open(Options{Title: "Goi video check", Width: 480, Height: 320})
	if err != nil {
		return err
	}
	defer w.Close()
	defer pool()()
	detached := false
	c := Video{ID: 1, Source: path, Speed: 1.5, Volume: .5, Detach: func() { detached = true }}
	var s VideoState
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		closed, err := w.Step(time.Now().Add(30*time.Millisecond), false, nil, func(f Frame) (bool, error) {
			w.BeginVideoFrame(f, 0)
			c.Box = image.Rect(0, 0, int(f.Width*f.Scale), int(270*f.Scale))
			c.Clip = c.Box
			s = w.PresentVideo(c)
			w.EndVideoFrame()
			if s.Err != nil {
				return true, s.Err
			}
			msg(w.video.player, "setMuted:", true)
			if w.surface.rep == 0 {
				im := image.NewRGBA(image.Rect(0, 0, int(f.Width*f.Scale), int(f.Height*f.Scale)))
				if err := w.Present(f, im, im.Bounds()); err != nil {
					return true, err
				}
			}
			if s.Ready && c.Serial == 0 {
				if len(s.Audio.Options) != 2 || s.Audio.Selected == 0 {
					return true, fmt.Errorf("missing audio options: %+v", s.Audio)
				}
				c.AudioID = 3 - s.Audio.Selected
				c.Seek, c.Serial, c.Play = 5*time.Second, 1, true
			}
			return false, nil
		})
		if err != nil {
			return err
		}
		if closed {
			return fmt.Errorf("unexpected close")
		}
		if s.Position > 5500*time.Millisecond {
			if s.Audio.Selected != c.AudioID {
				return fmt.Errorf("audio selection: %+v, want %d", s.Audio, c.AudioID)
			}
			v := &w.video
			if objc.Send[float32](v.player, sel("rate")) != 1.5 || objc.Send[float32](v.player, sel("volume")) != .5 {
				return fmt.Errorf("playback rate or volume not applied")
			}
			if !flag(v.layer, "isReadyForDisplay") {
				continue
			}
			if s.Duration != 30*time.Second || objc.Send[rect](v.layer, sel("videoRect")).W != 480 {
				return fmt.Errorf("unexpected video duration or size: %+v", s)
			}
			layers := msg(msg(w.view, "layer"), "sublayers")
			for i := 0; i < int(msg(layers, "count")); i++ {
				sibling := msg(layers, "objectAtIndex:", i)
				if sibling != v.mask && objc.Send[float64](sibling, sel("zPosition")) <= objc.Send[float64](v.mask, sel("zPosition")) {
					return fmt.Errorf("video obscures Goi overlay")
				}
			}
			w.BeginVideoFrame(Frame{}, 0)
			w.EndVideoFrame()
			if !detached {
				return fmt.Errorf("missing detach")
			}
			return nil
		}
	}
	return fmt.Errorf("video timeout: %+v", s)
}
