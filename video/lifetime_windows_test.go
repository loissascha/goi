//go:build amd64 && !gogpu && !sdl3

package video

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/loissascha/goi"
	"golang.org/x/sys/windows"
)

// Keep one HWND alive across playlist changes. Stress mode also retries
// the same URL after a truncated response. No external traffic or sound.
func TestWin32VideoReplacement(t *testing.T) {
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires an interactive desktop")
	}
	clip, err := os.ReadFile("../examples/video/check.mp4")
	if err != nil {
		t.Fatal(err)
	}
	var broken atomic.Bool
	broken.Store(os.Getenv("GOI_STRESS_WIN32") == "1")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if broken.Load() {
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Content-Length", strconv.Itoa(len(clip)))
			w.Write(clip[:16])
			return
		}
		http.ServeContent(w, r, "check.mp4", time.Time{}, bytes.NewReader(clip))
	}))
	defer server.Close()
	n := 4
	if os.Getenv("GOI_STRESS_WIN32") == "1" {
		n = 60
	}
	var p *Player
	var baseline [4]int
	// Media Foundation starts shared workers and hidden windows lazily.
	// Compare process-wide counts over the second half of a long run.
	warm := n / 2
	var started time.Time
	cycle := 0
	if !broken.Load() {
		cycle = 1
	}
	renderer := "software"
	if os.Getenv("GOI_TEST_D3D11") == "1" {
		renderer = "d3d11"
	}
	defer func() {
		if p != nil {
			p.Close()
		}
	}()
	err = goi.Run(goi.Options{Title: "Video replacement", Renderer: renderer, Width: 540, Height: 360, OnDemand: true}, func(u *goi.UI) {
		u.RequestRedrawAfter(40 * time.Millisecond)
		if p == nil {
			if cycle <= 1 {
				p, err = Open(server.URL + "/stream.mp4")
			} else {
				p, err = OpenReader(bytes.NewReader(clip))
			}
			if err != nil {
				t.Error(err)
				u.Close()
				return
			}
			p.SetVolume(0)
			p.Play()
			started = time.Now()
		}
		OverlayHeight(u, p, 180+float32(cycle%4)*30, func(o *goi.UI) { o.Button("button", "Video") })
		s := p.State()
		if time.Since(started) > 30*time.Second {
			t.Errorf("cycle %d timed out: %+v", cycle, s)
			u.Close()
			return
		}
		if cycle == 0 {
			if s.Err == nil {
				return
			}
			t.Log("truncated response:", s.Err)
			broken.Store(false)
		} else {
			if s.Err != nil {
				t.Error(cycle, s.Err)
				u.Close()
				return
			}
			if !s.Playing || s.Position < 300*time.Millisecond {
				return
			}
			if cycle == 2 || cycle%5 == 0 || cycle == n {
				got := videoResources(t)
				t.Logf("%d: GDI %d USER %d delegates %d", cycle, got[0], got[1], got[2])
				if cycle == warm {
					baseline = got
				}
				if cycle > warm && (got[0] > baseline[0]+2 || got[1] > baseline[1]+4 || got[2] > baseline[2] || got[3] > baseline[3]+120) {
					t.Errorf("native object growth: %v -> %v", baseline, got)
				}
			}
		}
		if err := p.Close(); err != nil {
			t.Error(cycle, err)
			u.Close()
			return
		}
		p = nil
		cycle++
		if cycle > n {
			u.Close()
		}
	})
	if err != nil || cycle != n+1 {
		t.Fatalf("cycle %d: %v", cycle, err)
	}
	if after := videoResources(t); after[2] != 0 {
		t.Errorf("delegates still registered after shutdown: %v", after)
	}
}

func videoResources(t *testing.T) [4]int {
	t.Helper()
	runtime.GC()
	gui := user32.NewProc("GetGuiResources")
	gdi, _, _ := gui.Call(uintptr(windows.CurrentProcess()), 0)
	user, _, _ := gui.Call(uintptr(windows.CurrentProcess()), 1)
	var handles uint32
	if ok, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessHandleCount").Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&handles))); ok == 0 {
		t.Error(err)
	}
	threads, _ := runtime.ThreadCreateProfile(nil)
	t.Log("process handles", handles, "Go threads", threads)
	count := 0
	delegates.Range(func(_, _ any) bool { count++; return true })
	return [4]int{int(gdi), int(user), count, int(handles)}
}
