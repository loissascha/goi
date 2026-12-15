//go:build goiwayland && !sdl3

package goi

import (
	"os"
	"testing"

	"github.com/loissascha/goi/internal/backend/wayland"
)

func TestWaylandAppReopen(t *testing.T) {
	if os.Getenv("GOI_WAYLAND_LIVE") != "1" {
		t.Skip("requires a visible Wayland session")
	}
	a := NewApp(AppOptions{ID: "io.example.Goi", Name: "First", QuitOnLastWindowClose: true})
	var closed int
	onClose := func(*Renderer) { closed++ }
	a.OpenWindow(Options{OnClose: onClose}, func(u *UI) {
		if u.Window().State().Title != "First" {
			t.Error("missing inherited title")
		}
		a.CloseWindow()
		if !a.OpenWindow(Options{Title: "Second", OnClose: onClose}, func(u *UI) {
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

// Opt in on a visible desktop. Opening a new process per run would hide
// descriptors leaked by the previous wayland.
func TestWaylandRepeatedRun(t *testing.T) {
	if os.Getenv("GOI_WAYLAND_LIVE") != "1" {
		t.Skip("set GOI_WAYLAND_LIVE=1 in a visible Wayland session")
	}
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
		err := Run(Options{
			Title: "Goi lifecycle check", Width: 320, Height: 180,
			OnClose: func(*Renderer) { closes++ },
		}, func(u *UI) {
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

func BenchmarkWaylandFrame(b *testing.B) { benchmarkIncrementalFrame(b) }

func TestWaylandInputSurvivesSkippedDraws(t *testing.T) {
	cache, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.close()
	clicks := 0
	s := windowState{cache: cache, theme: Dark(), frame: func(u *UI) {
		if u.Button("add", "Add") {
			clicks++
		}
	}}
	r := &Renderer{}
	r.resetAtlas()
	draw := func() {
		r.begin(800, 400, 2)
		if _, _, err := s.draw(r, 400, 200, 2); err != nil {
			t.Fatal(err)
		}
	}
	draw()
	box := s.targets[0].box
	// Target the bottom edge at 2x app zoom; using the raw coordinates
	// would miss the widget. The entire click arrives between draws.
	in := s.backendInput()
	for _, e := range []wayland.Event{
		{Kind: wayland.Motion, X: 2 * (box.X + 1), Y: 2 * (box.Y + box.H - 1)},
		{Kind: wayland.Press}, {Kind: wayland.Release},
		{Kind: wayland.Press}, {Kind: wayland.Leave}, {Kind: wayland.Blur},
	} {
		wayland.Deliver(&in, e, 2, 200)
	}
	draw()
	draw()
	if clicks != 1 || s.capture != "" || s.focus != "" {
		t.Fatalf("clicks=%d capture=%q focus=%q", clicks, s.capture, s.focus)
	}
}

func TestWaylandPasteStaysWithFocusedEditor(t *testing.T) {
	s := windowState{}
	s.targets = []target{{id: "a", edit: true}, {id: "b", edit: true}}
	s.focus = "a"
	in := s.backendInput()
	wayland.Deliver(&in, wayland.Event{Kind: wayland.Key, Sym: 0xff09}, 1, 100)
	wayland.Deliver(&in, wayland.Event{Kind: wayland.Paste, Target: "a", Text: "private"}, 1, 100)
	if s.focus != "b" || len(s.actions) != 0 {
		t.Fatal("delayed paste followed focus")
	}
}

func TestTitleBarCaptureAndCustomLayout(t *testing.T) {
	style := DefaultTitleBar(Dark())
	style.Left = []WindowButton{CloseButton}
	style.Right = []WindowButton{MaximizeButton, MinimizeButton}
	b, h, err := newTitleBar(Options{Scale: 2, TitleBar: &style}, Dark())
	if err != nil || h != 80 {
		t.Fatalf("height %d: %v", h, err)
	}
	s := &windowState{}
	f := wayland.Frame{Width: 800, Height: 640, BarHeight: 80}
	b.Layout(400, 40, s.window.Resizable, s.window.Maximized)
	if b.Count != 2 || WindowButton(b.Buttons[1].Button) != MinimizeButton {
		t.Fatal("maximize visible on fixed window")
	}
	send := func(kind wayland.Kind, x, y float32) bool {
		t.Helper()
		handled, closed, err := b.Input(wayland.Event{Kind: kind, X: x * 2, Y: y * 2}, f, s.capture != "", 2)
		if err != nil || !handled {
			t.Fatalf("chrome leaked into content: %v", err)
		}
		return closed
	}
	send(wayland.Motion, 24, 20)
	send(wayland.Press, 0, 0)
	send(wayland.Motion, 150, 90)
	if send(wayland.Release, 0, 0) {
		t.Fatal("release outside activated close")
	}
	send(wayland.Motion, 24, 20)
	send(wayland.Press, 0, 0)
	if !send(wayland.Release, 0, 0) {
		t.Fatal("custom close button missed")
	}
	s.capture = "slider"
	if handled, _, _ := b.Input(wayland.Event{Kind: wayland.Release}, f, s.capture != "", 2); handled {
		t.Fatal("stole captured widget release")
	}
}
