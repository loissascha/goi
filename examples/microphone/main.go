// Command microphone shows input levels without saving or playing audio.
package main

import (
	"context"
	"fmt"
	"log"
	"sync/atomic"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/sound"
)

func meter(in *sound.Input, peak *atomic.Int32, frames *atomic.Uint64) error {
	var block [480]int16
	for {
		n, err := in.Read(context.Background(), block[:])
		if err != nil {
			return err
		}
		var level int32
		frames.Add(uint64(n))
		for _, v := range block[:n] {
			level = max(level, int32(v), -int32(v))
		}
		for old := peak.Load(); level > old; old = peak.Load() {
			if peak.CompareAndSwap(old, level) {
				break
			}
		}
	}
}

func run() error {
	var devices []sound.InputDevice
	labels := []string{"System default"}
	var status error
	selected, open := 0, false
	type result struct {
		devices []sound.InputDevice
		err     error
	}
	results := make(chan result, 1)
	refresh := func() {
		list, err := sound.InputDevices()
		results <- result{list, err}
	}
	loading := true
	go refresh()
	apply := func(r result) {
		loading = false
		devices, status = r.devices, r.err
		labels = []string{"System default"}
		selected, open = 0, false
		for _, d := range devices {
			name := d.Name
			if name == "" {
				name = d.ID
			}
			if d.Monitor {
				name += " (playback monitor)"
			}
			labels = append(labels, name)
		}
	}
	var in *sound.Input
	var peak atomic.Int32
	var frames atomic.Uint64
	var level float32
	done := make(chan error, 1)
	stop := func() {
		if in != nil {
			in.Close()
			<-done
			in = nil
		}
	}
	defer stop()
	return goi.Run(goi.Options{Title: "Audio input", Width: 540, Height: 320, ScreenReader: goi.Backend == "goiweb"}, func(u *goi.UI) {
		u.Label("Live input level only. No playback or files.")
		if in == nil {
			if loading {
				select {
				case r := <-results:
					apply(r)
				default:
					u.Label("Finding inputs…")
					return
				}
			}
			u.Select("source", "Input", labels, &selected, &open, goi.SelectOptions{Mode: goi.SelectPopup})
			if u.Button("refresh", "Refresh devices") {
				loading = true
				go refresh()
				return
			}
			if u.Button("start", "Start listening") {
				o := sound.InputOptions{SampleRate: 48000, Channels: 1}
				if selected > 0 {
					o.DeviceID = devices[selected-1].ID
				}
				in, status = sound.NewInput(o)
				if status == nil {
					peak.Store(0)
					frames.Store(0)
					level = 0
					go func(src *sound.Input) { done <- meter(src, &peak, &frames) }(in)
				}
			}
			if status != nil {
				u.Label(status.Error())
			}
			return
		}
		select {
		case status = <-done:
			in.Close()
			in = nil
			return
		default:
		}
		if frames.Load() == 0 {
			u.Label("Opening: " + labels[selected])
		} else {
			u.Label("Listening: " + labels[selected])
		}
		level = max(level*.92, float32(peak.Swap(0))/32768)
		u.Progress(level)
		u.Label(fmt.Sprintf("%d frames captured, %d dropped", frames.Load(), in.DroppedFrames()))
		if u.Button("stop", "Stop listening") || u.Shortcut(goi.ModNone, goi.KeyEscape) {
			stop()
		}
	})
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
