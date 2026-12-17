//go:build !android && !sdl3 && !gogpu && (goiwayland || !goix11)

package wayland

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"io"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestFrameIntervals(t *testing.T) {
	c := client{geometry: Options{FrameInterval: 10 * time.Millisecond, IdleInterval: time.Second}}
	last := time.Now()
	c.pacer.Presented(false)
	if !c.nextFrame(time.Time{}).IsZero() {
		t.Fatal("delayed first frame")
	}
	if c.nextFrame(last).Sub(last) != time.Second {
		t.Fatal("unchanged frame not throttled")
	}
	c.frame.Events = []Event{{Kind: Motion}}
	if c.nextFrame(last).Sub(last) != 10*time.Millisecond {
		t.Fatal("input did not restore active rate")
	}
	c.frame.Events = nil
	c.pacer.Presented(false)
	c.forcePresent = true
	if c.nextFrame(last).Sub(last) != 10*time.Millisecond {
		t.Fatal("configure delayed by idle interval")
	}
}

func TestAlternatingBufferDamage(t *testing.T) {
	for _, rgba := range []bool{false, true} {
		var c client
		src := image.NewRGBA(image.Rect(0, 0, 4, 2))
		for i := range c.buffers {
			c.buffers[i] = buffer{width: 4, height: 2, rgba: rgba, data: make([]byte, 32), stale: src.Bounds()}
		}
		for i := range 8 {
			cur, other := &c.buffers[i%2], &c.buffers[1-i%2]
			cur.busy, other.busy = false, true
			prev := bytes.Clone(other.data)
			copy(src.Pix[4*i:], []byte{1, 2, 3, 255})
			x, y := i%4, i/4
			if err := c.updateBuffer(cur, src, image.Rect(x, y, x+1, y+1)); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(prev, other.data) {
				t.Fatal("busy buffer modified")
			}
			pixel := []byte{3, 2, 1, 255}
			if rgba {
				pixel = []byte{1, 2, 3, 255}
			}
			if !bytes.Equal(cur.data[:4*(i+1)], bytes.Repeat(pixel, i+1)) {
				t.Fatalf("frame %d: %v", i, cur.data)
			}
		}
	}
}

func TestReadbackCatchesUpReleasedView(t *testing.T) {
	var c client
	first, second := &c.buffers[0], &c.buffers[1]
	for _, b := range []*buffer{first, second} {
		*b = buffer{width: 7, height: 5, data: make([]byte, 7*5*4), rgba: true}
	}
	want := image.Rect(2, 1, 4, 2)
	c.geometry.ReadPixels = func(r image.Rectangle, dst []byte, stride int, bgra bool) error {
		if r != want || stride != 28 || bgra {
			t.Fatalf("readback %v stride=%d bgra=%t", r, stride, bgra)
		}
		dst[0] = 255
		return nil
	}
	second.busy = true
	if err := c.updateBuffer(first, nil, want); err != nil {
		t.Fatal(err)
	}
	if second.data[36] != 0 || first.data[36] != 255 {
		t.Fatal("incorrect readback origin or busy write")
	}
	first.busy, second.busy = true, false
	want = image.Rect(2, 1, 7, 5)
	if err := c.updateBuffer(second, nil, image.Rect(6, 4, 7, 5)); err != nil {
		t.Fatal(err)
	}
	if second.data[36] != 255 || !second.stale.Empty() {
		t.Fatal("released buffer did not catch up")
	}
}

func TestResizeReusesReleasedPool(t *testing.T) {
	c, _ := pair(t)
	c.frame = Frame{Width: 800, Height: 600, Scale: 1}
	b := &c.buffers[0]
	if err := c.prepare(b); err != nil {
		t.Fatal(err)
	}
	pool, view := b.pool, b.id
	b.stale = image.Rectangle{}
	c.frame.Width = 799
	if err := c.prepare(b); err != nil {
		t.Fatal(err)
	}
	if b.pool != pool || b.id == view || b.stale != image.Rect(0, 0, 799, 600) {
		t.Fatal("expected a fresh, fully invalidated view of the same pool")
	}
	c.frame.Width = 200
	if err := c.prepare(b); err != nil {
		t.Fatal(err)
	}
	if b.pool == pool || len(b.data) != 200*600*4 {
		t.Fatal("oversized pool retained")
	}
}

func words(values ...uint32) message {
	var m message
	for _, v := range values {
		m = binary.NativeEndian.AppendUint32(m, v)
	}
	return m
}

func TestFrameGatesAndResize(t *testing.T) {
	for _, first := range []string{"release", "callback"} {
		t.Run(first, func(t *testing.T) {
			c, _ := pair(t)
			c.surface = 6
			c.frame = Frame{Width: 10, Height: 12, Scale: 1}
			event := func(id, op uint32, args ...uint32) {
				t.Helper()
				if err := c.dispatch(id, op, words(args...)); err != nil {
					t.Fatal(err)
				}
			}
			if c.readyBuffer() != nil {
				t.Fatal("draw before initial configure")
			}
			event(c.shell, 0, 1)
			draw := func(f Frame) (*image.RGBA, bool, error) {
				return image.NewRGBA(image.Rect(0, 0, f.Width*f.Scale, f.Height*f.Scale)), false, nil
			}
			if err := c.present(c.readyBuffer(), draw); err != nil {
				t.Fatal(err)
			}
			event(c.callback, 0, 10)
			// A second frame uses another mapping while the first stays busy.
			if err := c.present(c.readyBuffer(), draw); err != nil {
				t.Fatal(err)
			}
			old := c.buffers[0].id
			event(c.top, 0, 14, 16, 0)
			event(c.shell, 0, 2)
			event(c.surface, 2, 2)
			if err := c.prepare(&c.buffers[0]); err == nil {
				t.Fatal("resized a busy buffer")
			}
			if first == "callback" {
				event(c.callback, 0, 20)
			} else {
				event(old, 0)
			}
			if c.readyBuffer() != nil {
				t.Fatal("one signal alone permitted drawing")
			}
			if first == "callback" {
				event(old, 0)
			} else {
				event(c.callback, 0, 20)
			}
			b := c.readyBuffer()
			if b != &c.buffers[0] {
				t.Fatal("did not choose released buffer")
			}
			if err := c.present(b, draw); err != nil {
				t.Fatal(err)
			}
			if b.width != 28 || b.height != 32 || b.id == old || c.buffers[1].width != 10 {
				t.Fatal("wrong mapping after simultaneous resize and scale change")
			}
			event(1, 1, old)
			if err := c.dispatch(1, 1, words(old)); err == nil {
				t.Fatal("accepted duplicate delete_id")
			}
			if c.id() != old || c.id() == old {
				t.Fatal("retired ID not recycled exactly once")
			}
		})
	}
}

type testSource struct {
	fd    int32
	at    time.Time
	ready func(int16, time.Time) error
}

func (s *testSource) interest() (unix.PollFd, time.Time) {
	return unix.PollFd{Fd: s.fd, Events: unix.POLLIN}, s.at
}
func (s *testSource) dispatchReady(events int16, now time.Time) error { return s.ready(events, now) }

func TestSuspendedWindowServicesIOAndClose(t *testing.T) {
	c, server := pair(t)
	c.wm, c.callback, c.configured = 6, 7, true
	var pipe [2]int
	if err := unix.Pipe2(pipe[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		t.Fatal(err)
	}
	defer unix.Close(pipe[0])
	defer unix.Close(pipe[1])
	// No frame callback will arrive. A timer wakes a pipe; the pipe wakes
	// the display. The client must still answer a ping and honor close.
	source := &testSource{fd: int32(pipe[0]), at: time.Now().Add(time.Millisecond)}
	source.ready = func(events int16, now time.Time) error {
		if events == 0 {
			if now.Before(source.at) {
				t.Fatal("early timer")
			}
			source.at = time.Time{}
			_, err := unix.Write(pipe[1], []byte{1})
			return err
		}
		if _, err := unix.Read(pipe[0], make([]byte, 1)); err != nil {
			return err
		}
		server.send(c.wm, 0, 456)
		server.send(c.top, 1)
		return server.err
	}
	guard := &testSource{fd: -1, at: time.Now().Add(time.Second), ready: func(int16, time.Time) error {
		return errors.New("event loop stalled")
	}}
	err := c.loop(func(Frame) (*image.RGBA, bool, error) {
		return nil, false, errors.New("drew while suspended")
	}, source, guard)
	if err != nil {
		t.Fatal(err)
	}
	id, op, m, err := server.receive()
	if err != nil || id != c.wm || op != 3 || m.word(0) != 456 || !c.closed {
		t.Fatalf("missing pong or close: %v", err)
	}
}

func TestApplicationWakesSuspendedWindow(t *testing.T) {
	c, _ := pair(t)
	c.callback, c.configured = 7, true
	fd, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	calls := 0
	source := &appSource{fd: fd, c: c, dispatch: func() bool { calls++; return true }}
	source.wake()
	source.wake()
	guard := &testSource{fd: -1, at: time.Now().Add(time.Second), ready: func(int16, time.Time) error { return errors.New("missed application wakeup") }}
	err = c.loop(func(Frame) (*image.RGBA, bool, error) { return nil, false, errors.New("drew while suspended") }, source, guard)
	if err != nil || calls != 1 || !c.closed {
		t.Fatalf("calls=%d closed=%v err=%v", calls, c.closed, err)
	}
}

func TestFragmentedStreamAndDisconnect(t *testing.T) {
	c, server := pair(t)
	data := words(c.pointer, 16<<16|4, 0, 0) // truncated axis payload
	for i, part := range [][]byte{data[:3], data[3:11], data[11:]} {
		if _, err := unix.Write(server.fd, part); err != nil {
			t.Fatal(err)
		}
		err := c.nextEvent()
		if i == 2 {
			if !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("short axis: %v", err)
			}
		} else if err != unix.EAGAIN {
			t.Fatalf("partial event: %v", err)
		}
	}
	if _, err := unix.Write(server.fd, data[:7]); err != nil {
		t.Fatal(err)
	}
	if err := unix.Shutdown(server.fd, unix.SHUT_WR); err != nil {
		t.Fatal(err)
	}
	if err := c.nextEvent(); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated stream: %v", err)
	}
}

func TestBackpressurePreservesDescriptorAndRequestOrder(t *testing.T) {
	c, server := pair(t)
	if err := unix.SetsockoptInt(c.fd, unix.SOL_SOCKET, unix.SO_SNDBUF, 4096); err != nil {
		t.Fatal(err)
	}
	// Fill the socket, then queue a real shared-memory pool request. allocate
	// closes its original memfd before the display starts reading again.
	for i := range 64 {
		c.send(1, 0, i)
	}
	if len(c.out) == 0 || c.err != nil {
		t.Fatalf("expected backpressure, got %v", c.err)
	}
	var b buffer
	if err := c.allocate(&b, 2, 2); err != nil {
		t.Fatal(err)
	}
	defer b.unmap()
	b.data[0] = 42
	for i := range 67 {
		if err := c.flush(); err != nil {
			t.Fatal(err)
		}
		id, op, m, err := server.receive()
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case i < 64:
			if id != 1 || m.word(0) != uint32(i) {
				t.Fatalf("out of order at %d", i)
			}
		case i == 64:
			if id != c.shm || op != 0 {
				t.Fatal("missing pool creation")
			}
		case i == 65:
			if op != 0 || m.word(0) != b.id {
				t.Fatal("missing buffer creation")
			}
		case i == 66:
			if op != 1 {
				t.Fatal("missing pool destroy")
			}
		}
	}
	if len(c.out) != 0 || len(server.fds) != 1 {
		t.Fatalf("pending=%d descriptors=%d", len(c.out), len(server.fds))
	}
	var value [1]byte
	if _, err := unix.Pread(server.fds[0], value[:], 0); err != nil || value[0] != 42 {
		t.Fatalf("bad deferred memfd: %v %v", value, err)
	}
}

func TestInputAcrossSeatLoss(t *testing.T) {
	c, server := pair(t)
	c.seat, c.seatVersion, c.keyboard, c.capabilities = 6, 5, 7, hasKeyboard|hasPointer
	for i := range 20000 {
		if err := c.enqueue(Event{Kind: Motion, X: float32(i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.enqueue(Event{Kind: Press}); err != nil {
		t.Fatal(err)
	}
	if err := c.updateSeat(0); err != nil {
		t.Fatal(err)
	}
	e := c.frame.Events
	if len(e) != 4 || e[0].X != 19999 || e[1].Kind != Press || e[2].Kind != Leave || e[3].Kind != Blur {
		t.Fatalf("lost transitions: %v", e)
	}
	if err := c.updateSeat(hasPointer | hasKeyboard); err != nil {
		t.Fatal(err)
	}
	if c.keyboard == 0 || c.keyboard == 7 || c.pointer == 0 || c.pointer == 5 {
		t.Fatal("stale input devices")
	}
	// An in-flight keymap from the old keyboard must not supply the next
	// keyboard's descriptor or be left open until process exit.
	server.request(server.fd, 7, 0, 1, 10)
	id, op, m, err := c.receive()
	if err != nil || len(c.fds) != 1 {
		t.Fatalf("missing keymap: %v", err)
	}
	fd := c.fds[0]
	if err := c.dispatch(id, op, m); err != nil {
		t.Fatal(err)
	}
	if _, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0); err != unix.EBADF || len(c.fds) != 0 {
		t.Fatal("stale keymap descriptor leaked")
	}
}
