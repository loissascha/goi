//go:build goiwin32 && !gogpu && !sdl3

package win32

import (
	"image"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/loissascha/goi/internal/backend"
	"golang.org/x/sys/windows"
)

func testWindow(t testing.TB) *Window {
	t.Helper()
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires an interactive desktop")
	}
	w := &Window{Config: backend.Config{Title: "Goi measurement", Width: 640, Height: 360, Scale: 1,
		Icon: image.NewRGBA(image.Rect(0, 0, 32, 32)),
		Open: func(backend.Driver, func(string) bool) {}, State: func(bool, bool, bool) {}, Dispatch: func() bool { return false },
		Input: backend.Input{SetPosition: func(float32, float32) {}, Motion: func(float32, float32) {}, Blur: func() {}, CancelDrag: func() {}},
	}}
	if err := w.Create(); err != nil {
		t.Fatal(err)
	}
	return w
}

type sample struct {
	gdi, user, privateKiB uintptr
	handles               uint32
	heapKiB               uint64
	goroutines            int
}

func resources(t *testing.T) sample {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	s := sample{heapKiB: stats.HeapAlloc / 1024, goroutines: runtime.NumGoroutine()}
	p := uintptr(windows.CurrentProcess())
	gui := user.NewProc("GetGuiResources")
	s.gdi, _, _ = gui.Call(p, 0)
	s.user, _, _ = gui.Call(p, 1)
	if ok, _, err := kernel.NewProc("GetProcessHandleCount").Call(p, uintptr(unsafe.Pointer(&s.handles))); ok == 0 {
		t.Fatal(err)
	}
	var counters struct {
		size, faults uint32
		sizes        [9]uintptr
	}
	counters.size = uint32(unsafe.Sizeof(counters))
	if ok, _, err := kernel.NewProc("K32GetProcessMemoryInfo").Call(p, uintptr(unsafe.Pointer(&counters)), uintptr(counters.size)); ok == 0 {
		t.Fatal(err)
	}
	s.privateKiB = counters.sizes[8] / 1024
	return s
}

func TestWindowLifetime(t *testing.T) {
	// Compare windows on the same thread. User32 and the input method
	// initialize per-thread state the first time a thread creates an HWND.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var baseline sample
	for i := 1; i <= 40; i++ {
		w := testWindow(t)
		im := image.NewRGBA(image.Rect(0, 0, 640, 360))
		err := w.present(im, im.Rect)
		w.Destroy()
		if err != nil {
			t.Fatal(err)
		}
		if i%10 == 0 {
			got := resources(t)
			t.Logf("%d: %+v", i, got)
			if i == 10 {
				baseline = got
			}
			if got.gdi > baseline.gdi+2 || got.user > baseline.user+2 || got.handles > baseline.handles+8 {
				t.Fatal("native object growth")
			}
		}
	}
}

func cpuTime(t *testing.T) time.Duration {
	var start, end, k, u windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &start, &end, &k, &u); err != nil {
		t.Fatal(err)
	}
	return time.Duration((uint64(k.HighDateTime)<<32|uint64(k.LowDateTime))+(uint64(u.HighDateTime)<<32|uint64(u.LowDateTime))) * 100
}

func TestActiveRate(t *testing.T) {
	w := testWindow(t)
	defer w.Destroy()
	var start, last time.Duration
	var frames int
	var im *image.RGBA
	err := w.Run(func(x, y int, _ float32) (*image.RGBA, image.Rectangle, bool, error) {
		now := frameTime()
		if im == nil {
			im = image.NewRGBA(image.Rect(0, 0, x, y))
			start = now
		}
		last = now
		frames++
		im.Pix[0]++
		return im, image.Rect(0, 0, 1, 1), frames == 61, nil
	})
	if err != nil || frames != 61 {
		t.Fatalf("frames=%d: %v", frames, err)
	}
	// Use a full second to tolerate scheduling jitter between the pump's
	// timestamp and the test callback on a loaded VM.
	if last-start < time.Second-5*time.Millisecond {
		t.Errorf("active frames started too early: %v", last-start)
	}
	t.Logf("60 active intervals: %v, %.2f Hz", last-start, 60/(last-start).Seconds())
}

func TestIdleRate(t *testing.T) {
	w := testWindow(t)
	defer w.Destroy()
	var start time.Time
	var cpu time.Duration
	var frames int
	var im *image.RGBA
	err := w.Run(func(x, y int, _ float32) (*image.RGBA, image.Rectangle, bool, error) {
		if im == nil {
			im = image.NewRGBA(image.Rect(0, 0, x, y))
			return im, im.Rect, false, nil
		}
		frames++
		if frames == 12 {
			start = time.Now()
			cpu = cpuTime(t)
		}
		return im, image.Rectangle{}, frames == 42, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	t.Logf("30 idle intervals: %v, %.2f Hz, CPU %v", elapsed, 30/elapsed.Seconds(), cpuTime(t)-cpu)
	if frames != 42 || elapsed < 2500*time.Millisecond {
		t.Error("idle backoff missing")
	}
}

func BenchmarkPresent(b *testing.B) {
	for _, dirty := range []image.Rectangle{image.Rect(0, 0, 640, 360), image.Rect(12, 12, 44, 44)} {
		b.Run(dirty.String(), func(b *testing.B) {
			w := testWindow(b)
			defer w.Destroy()
			im := image.NewRGBA(image.Rect(0, 0, 640, 360))
			if err := w.present(im, im.Rect); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := w.present(im, dirty); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
