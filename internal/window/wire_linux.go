//go:build goiwayland && !sdl3

// Package window implements Goi's experimental single-window Wayland client.
package window

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// Wayland messages use native-endian, four-byte-aligned words. Descriptors
// travel separately in stream order, not necessarily with their event header.
type wire struct {
	fd   int
	fds  []int
	next uint32
	free []uint32
	err  error
}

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
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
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
	var rights []byte
	if fd >= 0 {
		rights = unix.UnixRights(fd)
	}
	for len(b) > 0 {
		n, err := unix.SendmsgN(c.fd, b, rights, nil, unix.MSG_NOSIGNAL)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			c.err = err
			return
		}
		b = b[n:]
		rights = nil
	}
}

func (c *wire) read(b []byte) error {
	var control [256]byte
	for len(b) > 0 {
		n, oob, flags, _, err := unix.Recvmsg(c.fd, b, control[:], unix.MSG_CMSG_CLOEXEC)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if n == 0 {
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
			if flags&unix.MSG_CTRUNC != 0 || len(c.fds) > 64 {
				return errors.New("too many Wayland descriptors")
			}
		}
		b = b[n:]
	}
	return nil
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
	h := make(message, 8)
	if err := c.read(h); err != nil {
		return 0, 0, nil, err
	}
	size := h.word(1) >> 16
	if size < 8 || size%4 != 0 {
		return 0, 0, nil, errors.New("invalid Wayland event size")
	}
	b := make(message, size-8)
	return h.word(0), h.word(1) & 65535, b, c.read(b)
}
