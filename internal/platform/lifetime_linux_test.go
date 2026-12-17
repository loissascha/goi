//go:build !android && !sdl3 && !gogpu

package platform_test

import (
	"os"
	"testing"

	"github.com/loissascha/goi"
)

func requireDesktop(t *testing.T) {
	t.Helper()
	wayland := os.Getenv("GOI_WAYLAND_LIVE") == "1"
	x11 := os.Getenv("GOI_X11_LIVE") == "1"
	if (goi.Backend == "goiwayland" && wayland) || (goi.Backend == "goix11" && x11) ||
		(goi.Backend == "goilinux" && wayland && x11) {
		return
	}
	t.Skip("requires an opted-in visible Linux desktop")
}

func TestLinuxAppReopen(t *testing.T) {
	requireDesktop(t)
	a := goi.NewApp(goi.AppOptions{ID: "io.example.Goi", Name: "First", QuitOnLastWindowClose: true})
	var closed int
	onClose := func(*goi.Renderer) { closed++ }
	a.OpenWindow(goi.Options{OnClose: onClose}, func(u *goi.UI) {
		if u.Window().State().Title != "First" {
			t.Error("missing inherited title")
		}
		a.CloseWindow()
		if !a.OpenWindow(goi.Options{Title: "Second", OnClose: onClose}, func(u *goi.UI) {
			if closed != 1 || u.Window().State().Title != "Second" {
				t.Error("replacement opened before teardown or without title override")
			}
			u.Close()
		}) {
			t.Error("replacement refused")
			a.Quit()
		}
	})
	if err := a.Run(); err != nil || closed != 2 {
		t.Fatalf("closed=%d err=%v", closed, err)
	}
}

func TestLinuxBackendSelection(t *testing.T) {
	if goi.Backend != "goilinux" || os.Getenv("GOI_X11_LIVE") != "1" || os.Getenv("GOI_WAYLAND_LIVE") != "1" {
		t.Skip("requires a combined build with both live displays enabled")
	}
	// Reuse the same process, including after a failed socket connection.
	for _, tt := range []struct{ display, want string }{
		{os.Getenv("WAYLAND_DISPLAY"), "goiwayland"},
		{t.TempDir() + "/missing", "goix11"},
		{"", "goix11"},
		{os.Getenv("WAYLAND_DISPLAY"), "goiwayland"},
	} {
		t.Setenv("WAYLAND_DISPLAY", tt.display)
		got := ""
		err := goi.Run(goi.Options{Width: 320, Height: 180}, func(ui *goi.UI) {
			got = ui.Window().State().Backend
			ui.Close()
		})
		if err != nil || got != tt.want {
			t.Fatalf("WAYLAND_DISPLAY=%q: got %q, want %q: %v", tt.display, got, tt.want, err)
		}
	}
}

// Opt in on a visible desktop. Opening a new process per run would hide
// descriptors leaked by the previous window.
func TestLinuxRepeatedRun(t *testing.T) {
	requireDesktop(t)
	// Initialize Go's process-wide epoll/eventfd pair before measuring.
	// Otherwise its lazy creation during a later run looks like a leak.
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	reader.Close()
	writer.Close()
	var baseline int
	for i := range 6 {
		frames, closes := 0, 0
		err := goi.Run(goi.Options{
			Title: "Goi lifecycle check", Width: 320, Height: 180,
			OnClose: func(*goi.Renderer) { closes++ },
		}, func(u *goi.UI) {
			u.Label("Window lifecycle check")
			frames++
			if frames == 4 {
				u.Close()
			}
		})
		if err != nil || frames != 4 || closes != 1 {
			t.Fatalf("run %d: frames=%d closes=%d err=%v", i, frames, closes, err)
		}
		fds, err := os.ReadDir("/proc/self/fd")
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			baseline = len(fds)
		} else if len(fds) > baseline {
			t.Fatalf("run %d: %d open descriptors after warmup, now %d", i, baseline, len(fds))
		}
	}
}
