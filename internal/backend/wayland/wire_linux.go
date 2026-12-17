//go:build !android && !sdl3 && !gogpu && (goiwayland || !goix11)

// Package wayland implements Goi's single-window Wayland client.
package wayland

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// Wayland messages use native-endian, four-byte-aligned words. Descriptors
// travel separately in stream order, not necessarily with their event header.
type wire struct {
	fd      int
	fds     []int
	next    uint32
	free    []uint32
	retired map[uint32]bool
	err     error

	// Fragmented events survive a poll timeout. Message slices are borrowed
	// until the next receive; file descriptors are consumed in stream order.
	in         [1 << 16]byte
	start, end int
	out        []request
}

type request struct {
	data []byte
	fd   int // owned duplicate, or -1
}

// ErrUnavailable signals connection failure before any window callbacks ran.
var ErrUnavailable = errors.New("Wayland unavailable")

func connect() (*wire, error) {
	path := os.Getenv("WAYLAND_DISPLAY")
	if path == "" {
		path = "wayland-0"
	}
	if !filepath.IsAbs(path) {
		dir := os.Getenv("XDG_RUNTIME_DIR")
		if dir == "" {
			return nil, errors.New("XDG_RUNTIME_DIR is not set")
		}
		path = filepath.Join(dir, path)
	}
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if err = unix.Connect(fd, &unix.SockaddrUnix{Name: path}); err != nil {
		unix.Close(fd)
		return nil, fmt.Errorf("connect %s: %w", path, err)
	}
	return &wire{fd: fd, next: 1}, nil // object 1 is wl_display
}

func (c *wire) close() {
	unix.Close(c.fd)
	for _, fd := range c.fds {
		unix.Close(fd)
	}
	for _, r := range c.out {
		if r.fd >= 0 {
			unix.Close(r.fd)
		}
	}
}

func (c *wire) id() uint32 {
	// Only wl_display.delete_id permits reuse, even for one-shot callbacks.
	if n := len(c.free); n > 0 {
		id := c.free[n-1]
		c.free = c.free[:n-1]
		return id
	}
	c.next++
	return c.next
}

// Keep destroyed objects out of the free list until the display confirms
// deletion. Events already in flight can still refer to these objects.
func (c *wire) retire(id uint32) {
	if c.retired == nil {
		c.retired = make(map[uint32]bool)
	}
	c.retired[id] = true
}

func (c *wire) destroy(id, op uint32) {
	c.send(id, op)
	c.retire(id)
}

func (c *wire) send(id, op uint32, args ...any) { c.request(-1, id, op, args...) }
func (c *wire) request(fd int, id, op uint32, args ...any) {
	if c.err != nil {
		return
	}
	b := make([]byte, 8, 64)
	for _, arg := range args {
		switch v := arg.(type) {
		case uint32:
			b = binary.NativeEndian.AppendUint32(b, v)
		case int:
			b = binary.NativeEndian.AppendUint32(b, uint32(v))
		case string:
			b = binary.NativeEndian.AppendUint32(b, uint32(len(v)+1))
			b = append(b, v...)
			b = append(b, make([]byte, 4-len(v)%4)...)
		default:
			panic("unsupported Wayland argument")
		}
	}
	if len(b) > 65535 {
		c.err = errors.New("Wayland request too large")
		return
	}
	binary.NativeEndian.PutUint32(b, id)
	binary.NativeEndian.PutUint32(b[4:], uint32(len(b))<<16|op)
	// The caller may close its descriptor immediately. Retain a duplicate
	// until the first byte (and associated SCM_RIGHTS) has been written.
	if len(c.out) >= 1024 {
		c.err = errors.New("Wayland outgoing request queue full")
		return
	}
	if fd >= 0 {
		fd, c.err = unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
		if c.err != nil {
			return
		}
	}
	c.out = append(c.out, request{b, fd})
	if len(c.out) == 1 {
		c.err = c.flush()
	}
}

func (c *wire) flush() error {
	for len(c.out) > 0 {
		r := &c.out[0]
		var rights []byte
		if r.fd >= 0 {
			rights = unix.UnixRights(r.fd)
		}
		n, err := unix.SendmsgN(c.fd, r.data, rights, nil, unix.MSG_NOSIGNAL|unix.MSG_DONTWAIT)
		if err == unix.EINTR {
			continue
		}
		if err == unix.EAGAIN {
			return nil
		}
		if err != nil {
			return fmt.Errorf("send Wayland request: %w", err)
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		if r.fd >= 0 {
			unix.Close(r.fd)
			r.fd = -1
		}
		r.data = r.data[n:]
		if len(r.data) == 0 {
			r.data = nil
			if len(c.out) == 1 {
				c.out = c.out[:0]
			} else {
				c.out = c.out[1:]
			}
		}
	}
	return nil
}

// wait sleeps only after receive has drained all complete events. Additional
// descriptors (e.g. clipboard pipes) are returned with Revents populated.
// A zero deadline means no timer; a timeout returns without fabricating a frame.
func (c *wire) wait(deadline time.Time, extra ...unix.PollFd) error {
	if c.err != nil {
		return c.err
	}
	poll := append([]unix.PollFd{{Fd: int32(c.fd), Events: unix.POLLIN}}, extra...)
	if len(c.out) > 0 {
		poll[0].Events |= unix.POLLOUT
	}
	for {
		var timeout *unix.Timespec
		if !deadline.IsZero() {
			ts := unix.NsecToTimespec(max(0, time.Until(deadline).Nanoseconds()))
			timeout = &ts
		}
		_, err := unix.Ppoll(poll, timeout, nil)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return fmt.Errorf("poll Wayland display: %w", err)
		}
		copy(extra, poll[1:])
		if poll[0].Revents&unix.POLLNVAL != 0 {
			return unix.EBADF
		}
		if poll[0].Revents&(unix.POLLHUP|unix.POLLERR) != 0 {
			// Read any final protocol error before reporting a hangup.
			return nil
		}
		if poll[0].Revents&unix.POLLOUT != 0 {
			return c.flush()
		}
		return nil
	}
}

func (c *wire) read() error {
	if c.start != 0 {
		c.end = copy(c.in[:], c.in[c.start:c.end])
		c.start = 0
	}
	var control [256]byte
	for {
		n, oob, flags, _, err := unix.Recvmsg(c.fd, c.in[c.end:], control[:], unix.MSG_CMSG_CLOEXEC|unix.MSG_DONTWAIT)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if n == 0 {
			if c.end != 0 {
				return io.ErrUnexpectedEOF
			}
			return io.EOF
		}
		if oob != 0 {
			msgs, err := unix.ParseSocketControlMessage(control[:oob])
			if err != nil {
				return err
			}
			for _, msg := range msgs {
				fds, err := unix.ParseUnixRights(&msg)
				if err != nil {
					return err
				}
				c.fds = append(c.fds, fds...)
			}
		}
		if flags&unix.MSG_CTRUNC != 0 || len(c.fds) > 64 {
			return errors.New("too many Wayland descriptors")
		}
		c.end += n
		return nil
	}
}

type message []byte

func (m message) word(i int) uint32   { return binary.NativeEndian.Uint32(m[i*4:]) }
func (m message) fixed(i int) float32 { return float32(int32(m.word(i))) / 256 }
func (m message) str(i int) (string, error) {
	if len(m) < 4*(i+1) {
		return "", io.ErrUnexpectedEOF
	}
	n := m.word(i)
	b := m[4*(i+1):]
	if n == 0 || n > uint32(len(b)) || b[n-1] != 0 {
		return "", errors.New("invalid Wayland string")
	}
	return string(b[:n-1]), nil
}

func (c *wire) receive() (uint32, uint32, message, error) {
	if c.err != nil {
		return 0, 0, nil, c.err
	}
	for {
		b := message(c.in[c.start:c.end])
		if len(b) >= 8 {
			size := int(b.word(1) >> 16)
			if size < 8 || size%4 != 0 {
				return 0, 0, nil, fmt.Errorf("invalid Wayland event size %d for object %d", size, b.word(0))
			}
			if len(b) >= size {
				c.start += size
				return b.word(0), b.word(1) & 65535, b[8:size], nil
			}
		}
		if err := c.read(); err != nil {
			return 0, 0, nil, err
		}
	}
}
