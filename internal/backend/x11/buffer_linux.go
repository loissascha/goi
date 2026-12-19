//go:build !android && !sdl3 && !gogpu && (goix11 || !goiwayland)

package x11

import (
	"errors"
	"image"
	"os"
	"strings"
	"sync"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/shm"
	x "github.com/jezek/xgb/xproto"
	"github.com/loissascha/goi/internal/render"
	"golang.org/x/sys/unix"
)

// A clipboard owner may outlive the window that created it. Never write
// XGB's global decoder tables while that connection is consuming events.
// Fall back to PutImage instead of waiting for another app to claim it.
var extensionLock sync.RWMutex

type buffer struct {
	maxWords int
	shared   bool
	busy     bool
	seg      shm.Seg
	data     []byte
}

func (b *buffer) init(conn *xgb.Conn, screen *x.ScreenInfo) error {
	setup := x.Setup(conn)
	b.maxWords = int(setup.MaximumRequestLength)
	valid := false
	for _, d := range screen.AllowedDepths {
		for _, v := range d.Visuals {
			if v.VisualId == screen.RootVisual && v.RedMask == 0xff0000 && v.GreenMask == 0xff00 && v.BlueMask == 0xff {
				valid = true
			}
		}
	}
	if !valid || setup.ImageByteOrder != x.ImageOrderLSBFirst {
		return errors.New("X11 requires a little-endian RGB888 visual")
	}
	for _, f := range setup.PixmapFormats {
		if f.Depth == screen.RootDepth && f.BitsPerPixel == 32 {
			if strings.HasPrefix(os.Getenv("DISPLAY"), ":") && extensionLock.TryLock() {
				defer extensionLock.Unlock()
				b.shared = shm.Init(conn) == nil
			}
			return nil
		}
	}
	return errors.New("X11 requires 32 bits per pixel")
}

func (b *buffer) close(conn *xgb.Conn) {
	if b.seg != 0 {
		shm.Detach(conn, b.seg)
		unix.SysvShmDetach(b.data)
		b.seg = 0
	}
	b.data = nil
}

func (b *buffer) attach(conn *xgb.Conn, size int) bool {
	id, err := unix.SysvShmGet(unix.IPC_PRIVATE, size, unix.IPC_CREAT|0600)
	if err != nil {
		return false
	}
	defer unix.SysvShmCtl(id, unix.IPC_RMID, nil)
	data, err := unix.SysvShmAttach(id, 0, 0)
	if err != nil {
		return false
	}
	seg, err := shm.NewSegId(conn)
	if err != nil || shm.AttachChecked(conn, seg, uint32(id), true).Check() != nil {
		unix.SysvShmDetach(data)
		return false
	}
	b.seg, b.data = seg, data
	return true
}

func pack(dst []byte, src *image.RGBA, r image.Rectangle) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		start := src.PixOffset(r.Min.X, y)
		row := src.Pix[start : start+4*r.Dx()]
		render.CopyBGRA(dst, row)
		dst = dst[len(row):]
	}
}

func (c *client) present(src *image.RGBA, r image.Rectangle) error {
	b := &c.buffer
	if b.shared {
		size := render.PixelCapacity(len(b.data), 4*c.frame.Width*c.frame.Height)
		if len(b.data) != size {
			b.close(c.conn)
			b.shared = b.attach(c.conn, size)
		}
		if b.shared {
			if err := c.fill(b.data, src, r); err != nil {
				return err
			}
			w, h := uint16(r.Dx()), uint16(r.Dy())
			// Keep dispatching input and worker requests while the server
			// reads the mapping. Completion reopens the frame gate.
			b.busy = true
			shm.PutImage(c.conn, x.Drawable(c.win), c.gc, w, h, 0, 0, w, h, int16(r.Min.X), int16(r.Min.Y),
				c.screen.RootDepth, x.ImageFormatZPixmap, 1, b.seg, 0)
			return nil
		}
	}
	// Core PutImage has a 16-bit length in four-byte units, header included.
	limit := b.maxWords - 6
	if b.data == nil {
		b.data = make([]byte, 4*limit)
	}
	for left := r.Min.X; left < r.Max.X; left += limit {
		width := min(limit, r.Max.X-left)
		rows := limit / width
		for top := r.Min.Y; top < r.Max.Y; top += rows {
			height := min(rows, r.Max.Y-top)
			data := b.data[:4*width*height]
			if err := c.fill(data, src, image.Rect(left, top, left+width, top+height)); err != nil {
				return err
			}
			x.PutImage(c.conn, x.ImageFormatZPixmap, x.Drawable(c.win), c.gc, uint16(width), uint16(height), int16(left), int16(top), 0, c.screen.RootDepth, data)
		}
	}
	return nil
}

func (c *client) fill(data []byte, src *image.RGBA, r image.Rectangle) error {
	if read := c.opts.ReadPixels; read != nil {
		return read(r, data, 4*r.Dx(), true)
	}
	pack(data, src, r)
	return nil
}
