// Command stream drives a single persistent output from a producer goroutine.
package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"sync/atomic"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/sound"
)

const rate = 44100

func produce(ctx context.Context, out *sound.Stream, hz *atomic.Uint32) error {
	block := make([]int16, 512*2)
	phase := 0.0
	for {
		step := float64(math.Float32frombits(hz.Load())) / rate
		for i := 0; i < len(block); i += 2 {
			sample := int16(5000 * math.Sin(2*math.Pi*phase))
			block[i], block[i+1] = sample, sample
			phase += step
			phase -= math.Floor(phase)
		}
		if _, err := out.Write(ctx, block); err != nil {
			return err
		}
	}
}

func run() error {
	var out *sound.Stream
	var openErr error
	ctx, cancel := context.WithCancel(context.Background())
	frequency, volume := float32(220), float32(.4)
	var hz atomic.Uint32
	hz.Store(math.Float32bits(frequency))
	done := make(chan error, 1)
	playing, focused := false, false
	err := goi.Run(goi.Options{Title: "Streaming tone", Width: 540, Height: 390, ScreenReader: goi.Backend == "goiweb"}, func(u *goi.UI) {
		if !focused && u.Window().State().Focused {
			u.Focus("play")
			focused = true
		}
		u.Label("Space toggles playback. Escape mutes the tone.")
		label := "Play"
		if playing {
			label = "Mute"
		}
		toggle := u.Button("play", label)
		if u.Shortcut(goi.ModNone, goi.KeySpace) || toggle {
			playing = !playing
			toggle = true
		}
		if u.Shortcut(goi.ModNone, goi.KeyEscape) {
			playing = false
			toggle = true
		}
		u.Label("Frequency")
		u.Slider("pitch", &frequency, 55, 880, goi.SliderOptions{Step: 1})
		u.FloatField("frequency", &frequency, 55, 880, goi.FloatFieldOptions{Step: .5, Precision: 2, Suffix: "Hz"})
		hz.Store(math.Float32bits(frequency))
		u.Label("Gain")
		changed := u.Slider("volume", &volume, 0, 1, goi.SliderOptions{ShowValue: true})
		if playing && out == nil {
			// Browsers require a user gesture before opening audio.
			out, openErr = sound.NewStream(sound.StreamOptions{SampleRate: rate, Channels: 2})
			if openErr != nil {
				playing = false
			} else {
				out.SetVolume(0)
				go func(stream *sound.Stream) { done <- produce(ctx, stream, &hz) }(out)
			}
		}
		if out == nil {
			if openErr != nil {
				u.Label(openErr.Error())
			}
			return
		}
		if changed || toggle {
			gain := volume
			if !playing {
				gain = 0
			}
			out.FadeTo(gain, 20*time.Millisecond)
		}
		if err := out.Err(); err != nil {
			openErr = err
			out.Close()
			<-done
			out = nil
			playing = false
			u.Label(err.Error())
		} else {
			u.Label(fmt.Sprintf("%d frames submitted · %d short requests", out.SubmittedFrames(), out.Underruns()))
		}
	})
	cancel()
	if out == nil {
		return err
	}
	closeErr := out.Close()
	<-done
	if err != nil {
		return err
	}
	return closeErr
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
