//go:build !android && !sdl3 && !gogpu && (goiwayland || !goix11)

package wayland

import (
	"context"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/loissascha/goi/internal/fileuri"
	"golang.org/x/sys/unix"
)

const (
	plainText    = "text/plain"
	utf8Text     = "text/plain;charset=utf-8"
	maxClipboard = 1 << 20
)

// The compositor owns offer IDs; source and device IDs are client allocated.
// Only request data on an explicit paste, never on a selection notification.
type clipboard struct {
	press, dragSource                uint32
	c                                *client
	manager, version, device, serial uint32
	selection, drag                  uint32
	offers                           map[uint32]offer
	sources                          map[uint32]payload
	desktop                          transfer
	read, write, drop                transfer
}

type offer struct{ text, files, png, gnome string }
type payload struct {
	mime string
	data []byte
}

func (b *clipboard) bind(c *client) {
	if b.manager == 0 || c.seat == 0 || b.device != 0 {
		return
	}
	b.c = c
	c.frame.DragFiles = b.startDrag
	b.device = c.id()
	b.offers = make(map[uint32]offer)
	if b.sources == nil {
		b.sources = make(map[uint32]payload)
	}
	c.send(b.manager, 1, b.device, c.seat)
}

func (b *clipboard) close() {
	b.desktop.close()
	b.read.close()
	b.write.close()
	b.drop.close()
}

func (b *clipboard) detach() {
	if b.device == 0 {
		return
	}
	b.close()
	for id := range b.offers {
		b.discard(id)
	}
	// Keep the source ID recognizable until delete_id: a late send event
	// still carries a pipe that must be consumed in descriptor order.
	for id := range b.sources {
		if !b.c.retired[id] {
			b.c.destroy(id, 1)
			b.sources[id] = payload{}
		}
	}
	if b.version >= 2 {
		b.c.destroy(b.device, 2)
	}
	b.device, b.selection, b.drag, b.serial = 0, 0, 0, 0
	b.press, b.dragSource = 0, 0
	b.c.frame.DragFiles = nil
}

func (b *clipboard) discard(id uint32) {
	if _, ok := b.offers[id]; ok {
		b.c.send(id, 2) // wl_data_offer.destroy: no delete_id for server IDs
		delete(b.offers, id)
	}
}

func (b *clipboard) event(id, op uint32, m message) error {
	if b.c == nil {
		return nil
	}
	if id == b.device {
		switch op {
		case 0: // data_offer
			if len(m) != 4 {
				return io.ErrUnexpectedEOF
			}
			b.offers[m.word(0)] = offer{}
		case 1: // enter: keep drag offers separate from the clipboard
			if len(m) != 20 {
				return io.ErrUnexpectedEOF
			}
			b.drag = m.word(4)
			// With wl_data_device v1/v2 the drag action is implicitly
			// copy. Only accept URI lists for applications that opt in.
			if b.drag != 0 {
				if files := b.offers[b.drag].files; b.c.geometry.FileDrops && files != "" && !b.drop.active {
					b.c.send(b.drag, 0, m.word(0), files)
				} else {
					b.c.send(b.drag, 0, m.word(0), 0) // null MIME rejects the offer
				}
			}
		case 2, 4: // leave or drop
			if op == 4 && b.c.geometry.FileDrops {
				b.receive(&b.drop, b.drag, b.offers[b.drag].files, Drop, "")
			}
			b.discard(b.drag)
			b.drag = 0
		case 5: // selection
			if len(m) != 4 {
				return io.ErrUnexpectedEOF
			}
			if b.selection != m.word(0) {
				b.discard(b.selection)
			}
			b.selection = m.word(0)
		}
	} else if formats, ok := b.offers[id]; ok && op == 0 {
		name, err := m.str(0)
		if err != nil {
			return err
		}
		switch strings.ToLower(name) {
		case utf8Text, "text/plain; charset=utf-8", "utf8_string":
			formats.text = name
		case plainText:
			if formats.text == "" {
				formats.text = name
			}
		case "text/uri-list":
			formats.files = name
		case fileuri.GNOME:
			formats.gnome = name
		case "image/png":
			formats.png = name
		}
		b.offers[id] = formats
	} else if src, ok := b.sources[id]; ok {
		switch op {
		case 1: // send
			if len(b.c.fds) == 0 {
				return io.ErrUnexpectedEOF
			}
			fd := b.c.fds[0]
			b.c.fds = b.c.fds[1:]
			name, err := m.str(0)
			if name == fileuri.GNOME && src.mime == "text/uri-list" && id != b.dragSource && !b.write.active && len(src.data) <= maxClipboard {
				src = payload{name, fileuri.GNOMECopy(src.data)}
			}
			if err != nil || (name != src.mime && !(name == plainText && src.mime == utf8Text)) || b.write.active || unix.SetNonblock(fd, true) != nil {
				unix.Close(fd)
				return err
			}
			b.write.begin(fd, unix.POLLOUT)
			b.write.data = src.data
		case 2: // cancelled
			if id == b.dragSource {
				b.dragSource = 0
			}
			if src.mime == "" {
				break
			}
			b.c.destroy(id, 1)
			b.sources[id] = payload{}
		}
	}
	return b.c.err
}

// wl_data_device v1/v2 uses implicit copy. There is no finished event;
// release the previous drag on cancellation, the next drag or seat teardown.
func (b *clipboard) startDrag(data []byte) bool {
	if b.device == 0 || b.press == 0 {
		return false
	}
	if old := b.dragSource; old != 0 && b.sources[old].mime != "" {
		b.c.destroy(old, 1)
		b.sources[old] = payload{}
	}
	id := b.c.id()
	b.dragSource = id
	b.sources[id] = payload{"text/uri-list", data}
	b.c.send(b.manager, 0, id)
	b.c.send(id, 0, "text/uri-list")
	b.c.send(b.device, 0, id, b.c.surface, 0, b.press)
	b.press = 0
	return b.c.err == nil
}

func (b *clipboard) copyText(text string) bool {
	return text != "" && len(text) <= maxClipboard && b.publish(utf8Text, []byte(text))
}

func (b *clipboard) publish(mime string, data []byte) bool {
	if b.device == 0 || b.serial == 0 {
		return false
	}
	// Compositors may delay cancellation. Bound retained snapshots while
	// keeping an already-started write alive until the peer finishes.
	for old, src := range b.sources {
		if old != b.dragSource && src.mime != "" {
			b.c.destroy(old, 1)
			b.sources[old] = payload{}
		}
	}
	id := b.c.id()
	b.sources[id] = payload{mime, data}
	b.c.send(b.manager, 0, id)
	b.c.send(id, 0, mime)
	if mime == "text/uri-list" && len(data) <= maxClipboard {
		b.c.send(id, 0, fileuri.GNOME)
	}
	if mime == utf8Text {
		b.c.send(id, 0, plainText)
	}
	b.c.send(b.device, 1, id, b.serial)
	return b.c.err == nil
}

func (b *clipboard) paste(target string) {
	if target != "" {
		b.receive(&b.read, b.selection, b.offers[b.selection].text, Paste, target)
	}
}

func (b *clipboard) receive(t *transfer, id uint32, mime string, kind Kind, target string) {
	if t.active {
		return
	}
	b.startReceive(t, id, mime)
	if !t.active {
		return
	}
	t.complete = func(data []byte) error {
		if len(data) == 0 || !utf8.Valid(data) {
			return nil
		}
		return b.c.enqueue(Event{Kind: kind, Target: target, Text: string(data)})
	}
}

func (b *clipboard) startReceive(t *transfer, id uint32, mime string) {
	if mime == "" || t.active {
		return
	}
	var pipe [2]int
	if unix.Pipe2(pipe[:], unix.O_CLOEXEC) != nil {
		return
	}
	defer unix.Close(pipe[1])
	if unix.SetNonblock(pipe[0], true) != nil {
		unix.Close(pipe[0])
		return
	}
	b.c.request(pipe[1], id, 1, mime)
	t.begin(pipe[0], unix.POLLIN)
}

// A peer may stop reading or writing at any point. Limit each turn's work
// and abandon stalled transfers without blocking input or closing the app.
type transfer struct {
	ctx      context.Context
	limit    int
	abort    func()
	active   bool
	poll     unix.PollFd
	deadline time.Time
	data     []byte
	complete func([]byte) error
}

func (t *transfer) begin(fd int, events int16) {
	t.limit = maxClipboard
	t.active = true
	t.poll = unix.PollFd{Fd: int32(fd), Events: events}
	t.deadline = time.Now().Add(5 * time.Second)
}
func (t *transfer) close() {
	if t.active {
		unix.Close(int(t.poll.Fd))
		if t.abort != nil {
			t.abort()
		}
	}
	*t = transfer{}
}
func (t *transfer) interest() (unix.PollFd, time.Time) {
	if !t.active {
		return unix.PollFd{Fd: -1}, time.Time{}
	}
	return t.poll, t.deadline
}
func (t *transfer) dispatchReady(_ int16, now time.Time) error {
	if !now.Before(t.deadline) {
		t.close()
		return nil
	}
	fd := int(t.poll.Fd)
	if t.poll.Events == unix.POLLOUT {
		n, err := unix.Write(fd, t.data)
		if err == unix.EINTR || err == unix.EAGAIN {
			return nil
		}
		if err != nil || n == len(t.data) {
			t.close()
		} else {
			t.data = t.data[n:]
		}
		return nil
	}
	var chunk [16384]byte
	n, err := unix.Read(fd, chunk[:])
	if err == unix.EINTR || err == unix.EAGAIN {
		return nil
	}
	if err != nil || len(t.data)+n > t.limit {
		t.close()
		return nil
	}
	if n == 0 {
		t.abort = nil
		defer t.close()
		return t.complete(t.data)
	}
	t.data = append(t.data, chunk[:n]...)
	return nil
}
