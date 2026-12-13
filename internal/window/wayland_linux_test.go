//go:build goiwayland && !sdl3

package window

import (
	"bytes"
	"image"
	"image/color"
	"testing"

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
