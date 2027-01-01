//go:build !android && !sdl3 && (goiwayland || !goix11)

package wayland

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/loissascha/goi/internal/backend/linuxui"
	"golang.org/x/sys/unix"
)

// Exercise the real socket and descriptor path without a desktop session.
func pair(t *testing.T) (*client, *wire) {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := &client{wire: &wire{fd: fds[0], next: 10}, shm: 2, top: 3, shell: 4, pointer: 5, capabilities: hasPointer}
	server := &wire{fd: fds[1]}
	t.Cleanup(c.close)
	t.Cleanup(server.close)
	return c, server
}

func TestIMEBatch(t *testing.T) {
	c, server := pair(t)
	c.surface = 6
	c.ime.id = 7
	if err := c.imeEvent(0, words(6)); err != nil {
		t.Fatal(err)
	}
	c.updateIME("editor", false, true, [4]int{1, 2, 3, 4})
	for _, code := range []uint32{1, 5, 6, 7} {
		id, op, _, err := server.receive()
		if err != nil || id != 7 || op != code {
			t.Fatal(id, op, err)
		}
	}
	server.send(7, 3, "字")
	server.send(7, 2, "漢字", 3, 6)
	server.send(7, 5, 1)
	for i := 0; i < 3; i++ {
		id, op, m, err := c.receive()
		if err != nil || id != 7 {
			t.Fatal(id, err)
		}
		if len(c.frame.Events) != 0 {
			t.Fatal("input before done")
		}
		if err := c.dispatch(id, op, m); err != nil {
			t.Fatal(err)
		}
	}
	events := c.frame.Events
	if len(events) != 2 || events[0].Text != "字" || events[0].Kind != linuxui.Commit || events[1].Text != "漢字" || events[1].Start != 1 || events[1].Length != 1 {
		t.Fatal(events)
	}
	c.updateIME("other", true, false, [4]int{})
	if err := c.imeEvent(5, words(1)); err != nil || len(c.frame.Events) != 2 {
		t.Fatal("stale batch")
	}
}

func TestVideoIdleInhibitor(t *testing.T) {
	c, server := pair(t)
	c.surface = 6
	c.inhibitIdle(true) // protocol unavailable
	c.idleManager = 7
	c.inhibitIdle(true)
	token := c.inhibitor
	c.inhibitIdle(true)
	id, op, m, err := server.receive()
	if err != nil || id != 7 || op != 1 || token == 0 || !bytes.Equal(m, words(token, 6)) {
		t.Fatal(id, op, m, err)
	}
	c.inhibitIdle(false)
	c.inhibitIdle(false)
	c.suspended = true
	c.inhibitIdle(true)
	id, op, m, err = server.receive()
	if err != nil || id != token || op != 0 || len(m) != 0 || !c.retired[token] || c.inhibitor != 0 {
		t.Fatal(id, op, m, err)
	}
	if _, _, _, err := server.receive(); err != unix.EAGAIN {
		t.Fatal("unexpected extra idle request", err)
	}
}

func TestHiddenCursor(t *testing.T) {
	c, server := pair(t)
	c.enterSerial, c.inside = 123, true
	c.setCursor(linuxui.Hidden) // No shape protocol: leave the pointer restorable.
	c.cursor = 8
	c.setCursor(linuxui.Hidden)
	c.setCursor(linuxui.Hidden)
	c.setCursor(Default)
	id, op, m, err := server.receive()
	if err != nil || id != c.pointer || op != 0 || !bytes.Equal(m, words(123, 0, 0, 0)) {
		t.Fatal(id, op, m, err)
	}
	id, op, m, err = server.receive()
	if err != nil || id != c.cursor || op != 1 || !bytes.Equal(m, words(123, uint32(Default))) {
		t.Fatal(id, op, m, err)
	}
	if _, _, _, err := server.receive(); err != unix.EAGAIN {
		t.Fatal("unexpected extra cursor request", err)
	}
}

func TestSharedPixels(t *testing.T) {
	c, server := pair(t)
	var b buffer
	if err := c.allocate(&b, 1, 2); err != nil {
		t.Fatal(err)
	}
	defer b.unmap()
	// Non-zero origin and padded rows, as for an icon cropped from a sheet.
	src := image.NewRGBA(image.Rect(0, 0, 3, 3)).SubImage(image.Rect(1, 1, 2, 3)).(*image.RGBA)
	src.SetRGBA(1, 1, color.RGBA{10, 20, 30, 40})
	src.SetRGBA(1, 2, color.RGBA{80, 90, 100, 255})
	b.copyPixels(src)
	id, op, m, err := server.receive()
	if err != nil || id != c.shm || op != 0 || len(server.fds) != 1 || m.word(1) != 8 {
		t.Fatalf("bad shm pool: %d %d %v %v", id, op, m, err)
	}
	var data [8]byte
	if _, err := unix.Pread(server.fds[0], data[:], 0); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data[:], []byte{30, 20, 10, 40, 100, 90, 80, 255}) {
		t.Fatalf("ARGB8888: %v", data)
	}
}

func TestConfigureAndInputBeforeFrame(t *testing.T) {
	c, server := pair(t)
	c.frame = Frame{Width: 100, Height: 80, Scale: 1}
	server.send(c.top, 0, 240, 0, 0)
	server.send(c.pointer, 2, 0, -128, 320)
	server.send(c.pointer, 3, 1, 0, 0x110, 1)
	server.send(c.shell, 0, 123)
	for i := 0; i < 4; i++ {
		id, op, m, err := c.receive()
		if err != nil {
			t.Fatal(err)
		}
		if c.configured || c.frame.Width != 100 {
			t.Fatal("applied pending size before xdg_surface.configure")
		}
		if err := c.dispatch(id, op, m); err != nil {
			t.Fatal(err)
		}
	}
	f := c.frame
	if !c.configured || f.Width != 240 || f.Height != 80 || len(f.Events) != 2 ||
		f.Events[0] != (Event{Kind: Motion, X: -0.5, Y: 1.25}) || f.Events[1].Kind != Press {
		t.Fatalf("unexpected first frame: %+v", f)
	}
	id, op, m, err := server.receive()
	if err != nil || id != c.shell || op != 4 || m.word(0) != 123 {
		t.Fatalf("bad configure acknowledgement: %d %d %v %v", id, op, m, err)
	}
}

func TestSuspendAtConfigureBoundary(t *testing.T) {
	c, _ := pair(t)
	c.frame = Frame{Width: 640, Height: 480}
	var changes []bool
	c.initToplevel(Options{Width: 640, Height: 480, Suspend: func(hidden bool) {
		changes = append(changes, hidden)
	}})
	for _, top := range []message{words(0, 0, 4, 9), words(0, 0, 4, 9), words(0, 0, 0)} {
		before := len(changes)
		if err := c.dispatch(c.top, 0, top); err != nil || len(changes) != before {
			t.Fatal("premature suspension", changes, err)
		}
		if err := c.dispatch(c.shell, 0, words(88)); err != nil {
			t.Fatal(err)
		}
	}
	if len(changes) != 2 || !changes[0] || changes[1] {
		t.Fatal(changes)
	}
}

func TestWindowStateAtConfigureBoundary(t *testing.T) {
	c, server := pair(t)
	c.frame = Frame{Width: 640, Height: 480}
	c.initToplevel(Options{Width: 640, Height: 480, MinWidth: 300, MaxHeight: 900, Maximized: true})
	for _, op := range []uint32{8, 7, 9} {
		id, got, _, err := server.receive()
		if err != nil || id != c.top || got != op {
			t.Fatalf("expected request %d, got %d: %v", op, got, err)
		}
	}
	if err := c.dispatch(c.top, 0, words(1280, 960, 8, 1, 4)); err != nil {
		t.Fatal(err)
	}
	if c.frame.State.Maximized || c.frame.Width != 640 {
		t.Fatal("applied state before surface.configure")
	}
	if err := c.dispatch(c.shell, 0, words(88)); err != nil {
		t.Fatal(err)
	}
	if !c.frame.State.Maximized || !c.frame.State.Focused || c.frame.Width != 1280 {
		t.Fatal("missing maximize confirmation")
	}
	if err := c.frame.Window.Restore(); err != nil {
		t.Fatal(err)
	}
	if !c.frame.State.Maximized {
		t.Fatal("restore was treated as synchronous")
	}
	if err := c.dispatch(c.top, 0, words(0, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if err := c.dispatch(c.shell, 0, words(89)); err != nil {
		t.Fatal(err)
	}
	if c.frame.Width != 640 || c.frame.Height != 480 || c.frame.State != (State{}) {
		t.Fatal("restore lost normal size or retained stale state")
	}
}

func TestDecorationNegotiation(t *testing.T) {
	for _, tt := range []struct {
		name    string
		manager uint32
		forced  bool
		mode    uint32
		want    int
	}{
		{"unavailable", 0, false, 0, 40},
		{"server", 6, false, 2, 0},
		{"declined", 6, false, 1, 40},
		{"forced", 6, true, 0, 40},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := pair(t)
			c.decorations = tt.manager
			c.frame = Frame{Width: 500, Height: 300, Scale: 1}
			c.initToplevel(Options{Width: 500, Height: 300, ForceClient: tt.forced, BarHeight: 40})
			if (c.decoration != 0) != (tt.mode != 0) {
				t.Fatal("unexpected negotiation")
			}
			if tt.mode != 0 {
				if err := c.dispatch(c.decoration, 0, words(tt.mode)); err != nil {
					t.Fatal(err)
				}
				if c.frame.BarHeight != 0 {
					t.Fatal("changed mode before configure")
				}
			}
			c.applyConfigure()
			if c.frame.BarHeight != tt.want || c.frame.Height != 300+tt.want {
				t.Fatalf("bar=%d surface=%d", c.frame.BarHeight, c.frame.Height)
			}
			if err := c.configureTop(words(1440, 900, 4, 2)); err != nil {
				t.Fatal(err)
			}
			c.applyConfigure()
			if c.frame.BarHeight != 0 || c.frame.Height != 900 {
				t.Fatal("fullscreen retained title bar")
			}
			if err := c.configureTop(words(0, 0, 0)); err != nil {
				t.Fatal(err)
			}
			c.applyConfigure()
			if c.frame.BarHeight != tt.want || c.frame.Height != 300+tt.want {
				t.Fatal("restore changed content size")
			}
		})
	}
}

func TestMoveAndResizeSerials(t *testing.T) {
	c, server := pair(t)
	c.seat = 6
	w := Toplevel{c}
	w.Move(120)
	w.Resize(135, Bottom|Right)
	id, op, m, err := server.receive()
	if err != nil || id != c.top || op != 5 || m.word(0) != 6 || m.word(1) != 120 {
		t.Fatal("wrong move request")
	}
	id, op, m, err = server.receive()
	if err != nil || id != c.top || op != 6 || m.word(0) != 6 || m.word(1) != 135 || m.word(2) != 10 {
		t.Fatal("wrong corner resize request")
	}
}
