//go:build !android && !sdl3 && !gogpu && (goiwayland || !goix11)

package wayland

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestFileDragSource(t *testing.T) {
	c, server := pair(t)
	c.surface, c.seat, c.pointer, c.capabilities = 10, 6, 8, hasPointer
	b := &c.clipboard
	b.manager = 7
	b.bind(c)
	data := []byte("file:///tmp/one%20two\r\n")
	if b.startDrag(data) {
		t.Fatal("missing press accepted")
	}
	if err := c.input(c.pointer, 3, words(42, 1, 0x110, 1)); err != nil {
		t.Fatal(err)
	}
	if !b.startDrag(data) || b.startDrag(data) {
		t.Fatal("reused grab serial")
	}
	for i := range 4 {
		id, op, m, err := server.receive()
		if err != nil {
			t.Fatal(err)
		}
		if i == 3 && (id != b.device || op != 0 || !bytes.Equal(m, words(b.dragSource, c.surface, 0, 42))) {
			t.Fatalf("bad start_drag %v", m)
		}
	}
	src := b.dragSource
	if !b.copyText("independent") || b.sources[src].mime == "" {
		t.Fatal("clipboard replaced drag")
	}
	var pipe [2]int
	if err := unix.Pipe2(pipe[:], unix.O_NONBLOCK); err != nil {
		t.Fatal(err)
	}
	defer unix.Close(pipe[0])
	server.request(pipe[1], src, 1, "text/uri-list")
	unix.Close(pipe[1])
	if err := c.nextEvent(); err != nil || !b.write.active {
		t.Fatal("missing write", err)
	}
	if err := b.write.dispatchReady(unix.POLLOUT, time.Now()); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 128)
	if n, err := unix.Read(pipe[0], buf); err != nil || !bytes.Equal(buf[:n], data) {
		t.Fatal(n, err)
	}
	server.send(src, 2)
	if err := c.nextEvent(); err != nil || b.dragSource != 0 || b.sources[src].data != nil {
		t.Fatal("cancel failed", err)
	}
}

func TestOutputTransitions(t *testing.T) {
	c, _ := pair(t)
	c.compositorVersion, c.surface, c.registry = 5, 9, 10
	c.outputs = map[uint32]*output{20: {scale: 1, name: 5}, 21: {scale: 1, name: 6}}
	c.geometry.OnDemand = true
	c.pacer.Presented(false)
	c.pacer.Presented(false)
	for _, e := range []struct {
		id, op, arg uint32
		want        int
	}{
		{9, 0, 20, 1}, {21, 3, 2, 1}, {21, 2, 0, 1}, {9, 0, 21, 2}, {9, 1, 21, 1}, {9, 0, 21, 2}, {10, 1, 6, 1}, {9, 2, 3, 3}, {9, 1, 20, 3}, {9, 0, 20, 3},
	} {
		if err := c.dispatch(e.id, e.op, words(e.arg)); err != nil || c.pendingScale != e.want || c.pacer.Sleeping(&c.geometry) {
			t.Fatalf("%v scale=%d err=%v", e, c.pendingScale, err)
		}
	}
}

func TestClipboardWorkerLifetime(t *testing.T) {
	c, _ := pair(t)
	fd, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	s := &appSource{fd: fd, c: c, dispatch: func() bool { return false }}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	for _, closeFirst := range []bool{false, true} {
		detach := s.attachClipboard()
		result := make(chan error, 1)
		go func() {
			_, err, active := Clipboard(ctx, "image/png", false, nil, 1024)
			if !active {
				err = errors.New("skipped active window")
			}
			result <- err
		}()
		poll, _ := s.interest()
		if n, err := unix.Poll([]unix.PollFd{poll}, 1000); err != nil || n != 1 {
			detach()
			t.Fatal("worker failed to wake window", err)
		}
		if !closeFirst {
			if err := s.dispatchReady(unix.POLLIN, time.Now()); err != nil {
				detach()
				t.Fatal(err)
			}
		}
		detach()
		if err := <-result; !errors.Is(err, ErrUnavailable) {
			t.Fatal(err)
		}
		if _, _, active := Clipboard(ctx, "image/png", false, nil, 1024); active {
			t.Fatal("retained closed session")
		}
	}
}

func TestClipboardWindowFocus(t *testing.T) {
	attach := func() (*appSource, func()) {
		c, _ := pair(t)
		c.keyboard, c.capabilities = 6, hasKeyboard
		fd, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { unix.Close(fd) })
		s := &appSource{fd: fd, c: c, dispatch: func() bool { return false }}
		detach := s.attachClipboard()
		t.Cleanup(detach)
		return s, detach
	}
	focus := func(s *appSource, op uint32) {
		if err := s.c.input(s.c.keyboard, op, words(1, s.c.surface, 0)); err != nil {
			t.Fatal(err)
		}
	}
	a, closeA := attach()
	focus(a, 1)
	b, closeB := attach()
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	request := func(ctx context.Context) <-chan error {
		done := make(chan error, 1)
		go func() {
			_, err, active := Clipboard(ctx, "image/png", false, nil, 1024)
			if !active {
				err = errors.New("no attached window")
			}
			done <- err
		}()
		return done
	}
	wait := func(want *appSource) {
		t.Helper()
		pa, _ := a.interest()
		if a.requests == nil {
			pa.Fd = -1
		}
		pb, _ := b.interest()
		polls := []unix.PollFd{pa, pb}
		if n, err := unix.Poll(polls, 1000); err != nil || n != 1 ||
			(polls[0].Revents != 0) != (want == a) {
			t.Fatalf("want wake on fd %d, got %v: %v", want.fd, polls, err)
		}
	}
	serve := func(s *appSource) {
		t.Helper()
		wait(s)
		if err := s.dispatchReady(unix.POLLIN, time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	// Opening B must not steal A's focus. Start a real pipe read on A.
	clip := &a.c.clipboard
	clip.c, clip.device, clip.selection = a.c, 7, 8
	clip.offers = map[uint32]offer{8: {png: "image/png"}}
	read, cancel := context.WithCancel(ctx)
	defer cancel()
	done := request(read)
	serve(a)
	if !clip.desktop.active {
		t.Fatal("expected pending read")
	}
	focus(b, 1) // B enters before A receives leave
	other := request(ctx)
	serve(b)
	if err := <-other; err != ErrUnavailable {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; err != context.Canceled {
		t.Fatal(err)
	}
	serve(a)
	if clip.desktop.active {
		t.Fatal("cancellation missed original window")
	}
	focus(a, 2)
	focus(a, 1)
	focus(b, 2)
	done = request(ctx)
	wait(a)
	closeA()
	if err := <-done; err != ErrUnavailable {
		t.Fatal(err)
	}
	done = request(ctx)
	serve(b)
	if err := <-done; err != ErrUnavailable {
		t.Fatal(err)
	}
	closeB()
	if _, _, active := Clipboard(ctx, "image/png", false, nil, 1024); active {
		t.Fatal("retained closed window")
	}
}

func TestDesktopClipboard(t *testing.T) {
	c, server := pair(t)
	b := &c.clipboard
	c.seat, b.manager = 6, 7
	c.pointer, c.capabilities = 8, hasPointer
	if err := c.input(c.pointer, 3, words(42, 1, 0x110, 1)); err != nil || b.serial != 42 {
		t.Fatal("missing click serial", err)
	}
	c.frame.Events = nil
	b.bind(c)
	if _, _, _, err := server.receive(); err != nil {
		t.Fatal(err)
	}
	r := clipboardRequest{ctx: t.Context(), mime: "image/png", limit: 64 << 20, reply: make(chan clipboardResult, 1)}
	if err := b.exchange(r); !errors.Is(err, ErrNoFormat) {
		t.Fatal(err)
	}
	r.write = true
	r.data = []byte{0, 255, 1, 128}
	if err := b.exchange(r); err != nil {
		t.Fatal(err)
	}
	<-r.reply
	for range 3 {
		if _, _, _, err := server.receive(); err != nil {
			t.Fatal(err)
		}
	}
	const selected = uint32(0xff000001)
	server.send(b.device, 0, selected)
	server.send(selected, 0, r.mime)
	server.send(b.device, 5, selected)
	for range 3 {
		if err := c.nextEvent(); err != nil {
			t.Fatal(err)
		}
	}
	r.write = false
	if err := b.exchange(r); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := server.receive(); err != nil || len(server.fds) != 1 {
		t.Fatal(err)
	}
	if _, err := unix.Write(server.fds[0], r.data); err != nil {
		t.Fatal(err)
	}
	unix.Close(server.fds[0])
	server.fds = nil
	for range 2 {
		if err := b.desktop.dispatchReady(unix.POLLIN, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if got := <-r.reply; got.err != nil || !bytes.Equal(got.data, r.data) || len(c.frame.Events) > 0 {
		t.Fatal(got)
	}
	if err := b.exchange(r); err != nil {
		t.Fatal(err)
	}
	c.keyboardLost()
	if got := <-r.reply; got.err == nil || b.desktop.active {
		t.Fatal("read survived focus loss")
	}
}

func TestDropSeparateFromPaste(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		c, server := pair(t)
		b := &c.clipboard
		c.seat, b.manager = 6, 7
		c.geometry.FileDrops = enabled
		b.bind(c)
		if _, _, _, err := server.receive(); err != nil {
			t.Fatal(err)
		}
		const drag = uint32(0xff000003)
		const selected = uint32(0xff000002)
		server.send(b.device, 0, selected)
		server.send(selected, 0, plainText)
		server.send(b.device, 5, selected)
		server.send(b.device, 0, drag)
		server.send(drag, 0, "text/uri-list")
		server.send(drag, 0, utf8Text)
		server.send(b.device, 1, 123, c.surface, 0, 0, drag)
		server.send(b.device, 4)
		for range 8 {
			if err := c.nextEvent(); err != nil {
				t.Fatal(err)
			}
		}
		id, op, m, err := server.receive()
		if err != nil || id != drag || op != 0 || m.word(0) != 123 {
			t.Fatalf("bad accept: %d %d %v", id, op, err)
		}
		if enabled {
			if mime, err := m.str(1); err != nil || mime != "text/uri-list" {
				t.Fatalf("wrong format: %q %v", mime, err)
			}
			id, op, _, err = server.receive()
			if err != nil || id != drag || op != 1 || len(server.fds) != 1 {
				t.Fatal("missing receive pipe")
			}
			const data = "file:///tmp/a\r\n"
			if _, err := unix.Write(server.fds[0], []byte(data)); err != nil {
				t.Fatal(err)
			}
			unix.Close(server.fds[0])
			server.fds = nil
			for range 2 {
				if err := b.drop.dispatchReady(unix.POLLIN, time.Now()); err != nil {
					t.Fatal(err)
				}
			}
			if len(c.frame.Events) != 1 || c.frame.Events[0] != (Event{Kind: Drop, Text: data}) {
				t.Fatalf("bad drop: %v", c.frame.Events)
			}
		} else if m.word(1) != 0 || b.drop.active {
			t.Fatal("received unwanted drop")
		}
		id, op, _, err = server.receive()
		if err != nil || id != drag || op != 2 || b.selection != selected || b.read.active {
			t.Fatal("drag cleanup disturbed clipboard")
		}
	}
}

func TestClipboardRoundTrip(t *testing.T) {
	c, server := pair(t)
	b := &c.clipboard
	c.seat, b.manager, b.serial = 6, 7, 42
	b.bind(c)
	text := strings.Repeat("💡ü", 32000) // more than one pipeful
	if !b.copyText(text) {
		t.Fatal("copy refused")
	}
	var source uint32
	for range 5 {
		id, op, m, err := server.receive()
		if err != nil {
			t.Fatal(err)
		}
		if id == b.device && op == 1 && m.word(1) == 42 {
			source = m.word(0)
		}
	}
	if source == 0 {
		t.Fatal("missing selection or keyboard serial")
	}
	// Simulate the compositor offering our own selection back to us.
	const offer = uint32(0xff000001)
	server.send(b.device, 0, offer)
	server.send(offer, 0, utf8Text)
	server.send(offer, 0, plainText)
	server.send(b.device, 5, offer)
	for range 4 {
		if err := c.nextEvent(); err != nil {
			t.Fatal(err)
		}
	}
	b.paste("draft")
	id, op, m, err := server.receive()
	if err != nil || id != offer || op != 1 || len(server.fds) != 1 {
		t.Fatalf("bad receive request: %v", err)
	}
	name, err := m.str(0)
	if err != nil || name != utf8Text {
		t.Fatalf("wrong MIME type: %q", name)
	}
	server.request(server.fds[0], source, 1, name)
	unix.Close(server.fds[0])
	server.fds = nil
	if err := c.nextEvent(); err != nil {
		t.Fatal(err)
	}
	watches := newWatchSet([]eventSource{&b.read, &b.write})
	end := time.Now().Add(time.Second)
	for b.read.active || b.write.active {
		if time.Now().After(end) {
			t.Fatal("clipboard transfer stalled")
		}
		if err := watches.service(c.wire, end); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.frame.Events) != 1 || c.frame.Events[0] != (Event{Kind: Paste, Target: "draft", Text: text}) {
		t.Fatal("partial, duplicated or misdirected paste")
	}
}

func TestWheelAndTouchpadFrames(t *testing.T) {
	c, _ := pair(t)
	c.seatVersion = 8
	for _, ev := range []struct {
		op uint32
		m  message
	}{
		{9, words(0, 60)}, {4, words(0, 0, 2560)}, {5, nil},
		{4, words(0, 0, 160)}, {4, words(0, 0, 32)}, {5, nil},
		{9, words(1, 120)}, {4, words(0, 1, 2560)}, {5, nil},
	} {
		if err := c.input(c.pointer, ev.op, ev.m); err != nil {
			t.Fatal(err)
		}
	}
	got := c.frame.Events
	if len(got) != 3 || got[0] != (Event{Kind: Scroll, Lines: 0.5}) || got[1] != (Event{Kind: Scroll, Y: 0.75}) || got[2] != (Event{Kind: Scroll, Horizontal: 1}) {
		t.Fatalf("duplicate wheel distance or lost fractional motion: %+v", got)
	}
}

func TestTabletToolFrame(t *testing.T) {
	c, _ := pair(t)
	c.tablet.manager, c.seat, c.surface = 12, 13, 14
	c.geometry.WantPen = func() bool { return true }
	c.bindTablet()
	const tool = 0xff000005
	if err := c.dispatch(c.tablet.id, 1, words(tool)); err != nil {
		t.Fatal(err)
	}
	for _, e := range []struct {
		op uint32
		m  message
	}{
		{0, words(0x141)}, {6, words(1, 2, c.surface)}, {8, words(7)}, {10, words(256, 512)}, {11, words(32768)}, {13, words(384, 512)}, {18, words(22)},
		{9, nil}, {7, nil}, {18, words(23)},
	} {
		if err := c.dispatch(tool, e.op, e.m); err != nil {
			t.Fatal(err)
		}
	}
	got := c.frame.Events
	if len(got) != 5 || got[0].X != 1 || !got[0].Pen.HasTilt || got[0].Pen.TiltX != 1.5 || got[0].Pen.TiltY != 2 || !got[0].Pen.Eraser || got[0].Pen.Pressure < .5 || got[1].Kind != Press || got[3].Kind != Release || got[4].Kind != Leave {
		t.Fatal(got)
	}
}

func TestRepeatStopsOnReleaseAndFocusLoss(t *testing.T) {
	c, _ := pair(t)
	c.keyboard, c.capabilities = 6, hasKeyboard
	r := &c.repeat
	r.client = c
	r.configure(20, 350)
	now := time.Now()
	const code = 38
	press := func() { r.start(code, Event{Kind: Key, Rune: 'a'}, now, true) }
	press()
	if r.next != now.Add(350*time.Millisecond) || r.interval != 50*time.Millisecond {
		t.Fatal("ignored compositor repeat settings")
	}
	for _, keycode := range []uint32{20, code - 8} {
		if err := c.input(c.keyboard, 3, words(1, 0, keycode, 0)); err != nil {
			t.Fatal(err)
		}
		if r.next.IsZero() != (keycode == code-8) {
			t.Fatal("wrong key cancelled repeat")
		}
	}
	press()
	if err := c.input(c.keyboard, 2, words(1, 2)); err != nil || !r.next.IsZero() {
		t.Fatal("repeat survived focus loss")
	}
	r.configure(0, 350)
	press()
	if !r.next.IsZero() {
		t.Fatal("zero repeat rate was ignored")
	}
}
