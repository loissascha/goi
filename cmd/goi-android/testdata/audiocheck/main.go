// Command audiocheck exercises Android output with silent samples.
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/sound"
)

func check(ctx context.Context) (err error) {
	out, err := sound.NewStream(sound.StreamOptions{SampleRate: 48000, Channels: 2})
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
	}()
	block := make([]int16, 4800*2)
	if _, err := out.Write(ctx, block); err != nil {
		return err
	}
	// A one-frame clip must drain even below the AudioTrack start threshold.
	clip, err := sound.NewPCM([]int16{0}, 44100, 1)
	if err != nil {
		return err
	}
	defer clip.Close()
	for range 2 {
		if err := clip.Play(); err != nil {
			return err
		}
		for clip.Playing() {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(10 * time.Millisecond):
			}
		}
		if err := clip.Err(); err != nil {
			return err
		}
		if clip.PositionFrames() != 1 {
			return fmt.Errorf("short clip: %d frames", clip.PositionFrames())
		}
	}
	before := out.SubmittedFrames()
	for range 5 {
		if _, err := out.Write(ctx, block); err != nil {
			return err
		}
	}
	if out.SubmittedFrames() <= before {
		return fmt.Errorf("stream did not advance")
	}
	return nil
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	status := "Ready"
	busy := false
	err := goi.Run(goi.Options{Title: "Audio check", OnDemand: true}, func(u *goi.UI) {
		select {
		case err := <-result:
			busy = false
			status = "PASS: short clips and stereo stream"
			if err != nil {
				status = err.Error()
			}
		default:
		}
		if u.Button("check", "Check muted playback") && !busy {
			busy, status = true, "Testing..."
			wake := u.Waker()
			go func() {
				ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				result <- check(ctx)
				wake.RequestRedraw()
			}()
		}
		u.Label(status)
	})
	if err != nil {
		log.Fatal(err)
	}
}
