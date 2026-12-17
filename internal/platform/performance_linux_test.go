//go:build (goiwayland || goix11) && !sdl3

package platform_test

import (
	"fmt"
	"image"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/gles"
	"github.com/loissascha/goi/internal/render/software"
	"golang.org/x/sys/unix"
)

// Excludes the window manager and presentation. Each step changes the
// viewport and forces a complete repaint, including readback on GLES.
func BenchmarkLinuxResize(b *testing.B) {
	for _, name := range []string{"software", "gles"} {
		b.Run(name, func(b *testing.B) {
			var gpu *gles.Device
			if name == "gles" {
				if os.Getenv("GOI_GLES_LIVE") != "1" {
					b.Skip("requires EGL")
				}
				var err error
				gpu, err = gles.Open()
				if err != nil {
					b.Fatal(err)
				}
				defer gpu.Close()
			}
			var r render.Encoder
			var history render.History
			r.ResetAtlas()
			draw := func(i int) {
				w := 1920 + i%64
				r.Begin(w, 1080, 1)
				r.SetDrawColor(31, 53, 71, 255)
				r.Clear()
				r.SetDrawColor(255, 0, 0, 255)
				r.RenderFillRect(&render.Rect{X: float32(w - 16), Y: 1064, W: 16, H: 16})
				if gpu != nil {
					if _, err := gpu.Render(&r.Frame, &history); err != nil {
						b.Fatal(err)
					}
				} else {
					software.Redraw(&r.Frame, &history)
				}
				if p := r.Frame.Pixels; p.Bounds() != image.Rect(0, 0, w, 1080) || p.RGBAAt(w-1, 1079).R != 255 || p.RGBAAt(w-17, 1079).R != 31 {
					b.Fatal("stale resized frame")
				}
			}
			for i := range 64 {
				draw(i)
			}
			i := 0
			for b.Loop() {
				draw(i)
				i++
			}
		})
	}
}

func processCPU(t *testing.T) time.Duration {
	var r unix.Rusage
	if err := unix.Getrusage(unix.RUSAGE_SELF, &r); err != nil {
		t.Fatal(err)
	}
	return time.Duration(r.Utime.Nano() + r.Stime.Nano())
}

// A diagnostic rather than a CPU threshold: compositor rate, visibility
// and the machine running the test influence both timings.
func TestLinuxIdleCost(t *testing.T) {
	requireDesktop(t)
	var start time.Time
	var cpu time.Duration
	var frames int
	err := goi.Run(goi.Options{Title: "Goi idle check", Width: 540, Height: 360}, func(u *goi.UI) {
		for i := range 6 {
			u.Button(fmt.Sprint(i), "Static button")
		}
		if frames == 20 {
			start = time.Now()
			cpu = processCPU(t)
		}
		frames++
		if !start.IsZero() && time.Since(start) >= 3*time.Second {
			t.Logf("%s: %.1f callbacks/s, %.2f ms process CPU/s", u.Window().State().Backend, float64(frames-21)/time.Since(start).Seconds(), float64(processCPU(t)-cpu)/1e6/time.Since(start).Seconds())
			u.Close()
		}
	})
	if err != nil || frames <= 21 {
		t.Fatalf("frames=%d: %v", frames, err)
	}
}

func TestLinuxLifetime(t *testing.T) {
	requireDesktop(t)
	if os.Getenv("GOI_LIFETIME") != "1" {
		t.Skip("set GOI_LIFETIME=1 for the extended run")
	}
	var baselineFD, baselineG int
	for i := range 16 {
		renderer := "software"
		if i%2 == 1 && os.Getenv("GOI_GLES_LIVE") == "1" {
			renderer = "gles"
		}
		frames, closed := 0, 0
		err := goi.Run(goi.Options{Title: "Goi lifetime", Renderer: renderer, Width: 520 + 20*(i%3), Height: 320, OnClose: func(*goi.Renderer) { closed++ }}, func(u *goi.UI) {
			u.Label("Animated lifetime check")
			u.Progress(float32(frames) / 90)
			frames++
			if frames == 90 {
				u.Close()
			}
		})
		if err != nil || frames != 90 || closed != 1 {
			t.Fatalf("run %d: frames=%d closes=%d: %v", i, frames, closed, err)
		}
		if (i+1)%4 != 0 {
			continue
		}
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		fds, err := os.ReadDir("/proc/self/fd")
		if err != nil {
			t.Fatal(err)
		}
		g := runtime.NumGoroutine()
		var usage unix.Rusage
		if err := unix.Getrusage(unix.RUSAGE_SELF, &usage); err != nil {
			t.Fatal(err)
		}
		stat, err := os.ReadFile("/proc/self/statm")
		if err != nil {
			t.Fatal(err)
		}
		var total, rss int64
		if _, err := fmt.Sscan(string(stat), &total, &rss); err != nil {
			t.Fatal(err)
		}
		t.Logf("windows=%d fd=%d goroutines=%d live heap=%.2f MiB RSS=%.1f MiB peak RSS=%.1f MiB", i+1, len(fds), g, float64(m.HeapAlloc)/(1<<20), float64(rss)*float64(os.Getpagesize())/(1<<20), float64(usage.Maxrss)/1024)
		if i == 3 {
			baselineFD, baselineG = len(fds), g
		} else if len(fds) > baselineFD || g > baselineG+1 {
			t.Fatalf("resources grew from fd=%d goroutines=%d", baselineFD, baselineG)
		}
	}
}
