//go:build ios && cgo

// Muted simulator probe. Run via scripts/check-ios-playback.sh.
package main

/*
#include <stdint.h>
extern void goiRemoteState(uintptr_t token,int state);
extern void interruptAudio(void);
extern int playbackCategory(void);
*/
import "C"

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/sound"
)

func check() error {
	clip, err := sound.NewPCM(make([]int16, 48000*8), 48000, 1)
	if err != nil {
		return err
	}
	defer clip.Close()
	clip.SetVolume(0)
	opts := sound.StreamOptions{SampleRate: 48000, Channels: 1}
	initial := C.playbackCategory()
	if err = clip.Play(); err != nil {
		return err
	}
	if C.playbackCategory() == 0 {
		return fmt.Errorf("foreground clip missing playback category")
	}
	fg, err := sound.NewStream(opts)
	if err != nil {
		return err
	}
	defer fg.Close()
	fg.SetVolume(0)
	time.Sleep(300 * time.Millisecond)
	if clip.PositionFrames() <= 2880 || fg.SubmittedFrames() <= 2880 {
		return fmt.Errorf("foreground audio stalled: %v, %v", clip.Err(), fg.Err())
	}
	clip.Stop()
	if C.playbackCategory() == 0 {
		return fmt.Errorf("active stream lost playback category")
	}
	if err := fg.Close(); err != nil {
		return err
	}
	if C.playbackCategory() != initial {
		return fmt.Errorf("playback category not restored")
	}
	if err = clip.SetBackgroundPlayback(true); err != nil {
		return err
	}
	if err = clip.Play(); err != nil {
		return err
	}
	if other, err := sound.NewBackgroundStream(opts); err == nil {
		other.Close()
		return fmt.Errorf("two background sessions acquired controls")
	}
	time.Sleep(time.Second)
	C.goiRemoteState(1, 1)
	time.Sleep(200 * time.Millisecond)
	at := clip.PositionFrames()
	time.Sleep(300 * time.Millisecond)
	if at <= 2880 || clip.PositionFrames() != at {
		return fmt.Errorf("pause: %d -> %d, %v", at, clip.PositionFrames(), clip.Err())
	}
	C.goiRemoteState(1, 0)
	time.Sleep(500 * time.Millisecond)
	if clip.PositionFrames() <= at {
		return fmt.Errorf("resume: %v", clip.Err())
	}
	C.goiRemoteState(1, -1)
	time.Sleep(300 * time.Millisecond)
	if clip.Playing() || clip.Err() != nil {
		return fmt.Errorf("stop: %v", clip.Err())
	}
	stream, err := sound.NewBackgroundStream(opts)
	if err != nil {
		return err
	}
	defer stream.Close()
	stream.SetVolume(0)
	C.goiRemoteState(1, -1) // previous owner cannot stop the stream
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err = stream.Write(ctx, make([]int16, 24000)); err != nil {
		return err
	}
	C.interruptAudio()
	select {
	case <-stream.Done():
		return stream.Err()
	case <-ctx.Done():
		return fmt.Errorf("stream survived interruption")
	}
}

func main() {
	started := false
	goi.Run(goi.Options{OnDemand: true}, func(u *goi.UI) {
		u.Label("Silent audio test")
		if !started {
			started = true
			go func() {
				result := "PASS"
				if err := check(); err != nil {
					result = err.Error()
				}
				os.WriteFile(filepath.Join(os.TempDir(), "playback-result"), []byte(result), 0600)
			}()
		}
	})
}
