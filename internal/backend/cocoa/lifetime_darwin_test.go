//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"fmt"
	"image"
	"os"
	"runtime"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// Opt in separately: this repeatedly activates visible windows for roughly
// one second each. Run with -count=1 so resource measurements aren't cached.
func TestCocoaLifetime(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("GOI_COCOA_WINDOWS"))
	if n < 4 {
		t.Skip("set GOI_COCOA_WINDOWS to at least 4 on a Metal desktop")
	}
	done := make(chan error)
	mainThread <- func() {
		var baseline int
		for i := 1; i <= n; i++ {
			if err := lifetimeWindow(i); err != nil {
				done <- fmt.Errorf("window %d: %w", i, err)
				return
			}
			if activeWindow != nil || current.Load() != nil || msg(app, "activationPolicy") != accessory {
				done <- fmt.Errorf("window %d retained AppKit state", i)
				return
			}
			if i == 4 || i%10 == 0 || i == n {
				runtime.GC()
				files, err := os.ReadDir("/dev/fd")
				if err != nil {
					done <- err
					return
				}
				var mem runtime.MemStats
				runtime.ReadMemStats(&mem)
				var usage syscall.Rusage
				if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
					done <- err
					return
				}
				t.Logf("%d windows: %d descriptors, %d goroutines, %.1f MiB live Go heap, %.1f MiB peak RSS", i, len(files), runtime.NumGoroutine(), float64(mem.HeapAlloc)/(1<<20), float64(usage.Maxrss)/(1<<20))
				if i == 4 {
					baseline = len(files)
				}
				if len(files) > baseline+8 {
					done <- fmt.Errorf("descriptor count grew from %d to %d", baseline, len(files))
					return
				}
			}
		}
		done <- nil
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func lifetimeWindow(i int) (err error) {
	w, err := Open(Options{Title: "Goi lifecycle", Width: 480, Height: 300, FileDrops: i%4 < 2, DisplaySync: true})
	if err != nil {
		return err
	}
	defer w.Close()
	var gpu *Metal
	if i%2 == 0 {
		gpu, err = w.NewMetal()
		if err != nil {
			return err
		}
		defer func() {
			if e := gpu.Close(); err == nil {
				err = e
			}
		}()
	}
	frame := metalFixture()
	var pixels *image.RGBA
	for count := 0; count < 60; {
		closed, err := w.Step(time.Now().Add(time.Second/60), true, nil, func(f Frame) (bool, error) {
			// Exercise backing-store changes without requiring two monitors.
			f.Scale = float64(1 + (count/20)%2)
			frame.Size = image.Pt(int(f.Width*f.Scale), int(f.Height*f.Scale))
			count++
			if gpu != nil {
				frame.Background[0] = float32(count) / 60
				shown, err := gpu.Present(frame, f.Scale)
				if shown {
					frame.Atlas = nil
				}
				if !shown && err == nil {
					err = fmt.Errorf("missing drawable")
				}
				return false, err
			}
			if pixels == nil || pixels.Rect.Size() != frame.Size {
				pixels = image.NewRGBA(image.Rectangle{Max: frame.Size})
			}
			pixels.Pix[0], pixels.Pix[3] = byte(count), 255
			return false, w.Present(f, pixels, image.Rect(0, 0, 1, 1))
		})
		if err != nil {
			return err
		}
		if closed {
			return fmt.Errorf("closed before frame 60")
		}
	}
	return nil
}
