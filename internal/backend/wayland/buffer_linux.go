//go:build !android && !sdl3 && (goiwayland || !goix11)

package wayland

import (
	"errors"
	"image"
	"image/draw"

	"github.com/loissascha/goi/internal/render"
	"golang.org/x/sys/unix"
)

type buffer struct {
	id            uint32
	pool          uint32
	width, height int
	data          []byte
	busy          bool
	rgba          bool
	stale         image.Rectangle // union of changes since this buffer was last written
}

// DRM_FORMAT_ABGR8888 has RGBA byte order in wl_shm. Unlike the mandatory
// ARGB8888, it must be advertised by the compositor before use.
const shmABGR8888 uint32 = 0x34324241

func (b *buffer) unmap() {
	if b.data != nil {
		unix.Munmap(b.data)
		*b = buffer{}
	}
}

func (c *client) bindScale(display *client) {
	if display.fractionalManager == 0 || display.viewporter == 0 {
		return
	}
	c.viewport = c.id()
	c.send(display.viewporter, 1, c.viewport, c.surface)
	c.fractional = c.id()
	c.send(display.fractionalManager, 1, c.fractional, c.surface)
}

func (c *client) prepare(b *buffer) error {
	if b.busy {
		return errors.New("Wayland buffer still in compositor use")
	}
	if c.frame.Scale120 != 0 {
		// The viewport maps the full rounded buffer to logical units.
		// Never multiply a fractional preference by the integer hint.
		c.pendingScale = 1
	}
	if c.pendingScale > 0 && c.pendingScale != c.frame.Scale {
		c.frame.Scale = c.pendingScale
		c.send(c.surface, 8, c.frame.Scale) // set_buffer_scale
	}
	f := c.frame
	if f.Scale < 1 || f.Scale > 64 || f.Width <= 0 || f.Height <= 0 || f.Width > 32768/f.Scale || f.Height > 32768/f.Scale {
		return errors.New("Wayland surface dimensions too large")
	}
	w, h := f.Pixels(f.Width), f.Pixels(f.Height)
	if w > 32768 || h > 32768 {
		return errors.New("Wayland scaled dimensions too large")
	}
	if f.Scale120 != 0 && (c.destWidth != f.Width || c.destHeight != f.Height) {
		c.send(c.viewport, 2, f.Width, f.Height)
		c.destWidth, c.destHeight = f.Width, f.Height
		c.forcePresent = true
	}
	if b.width == w && b.height == h {
		return nil
	}
	if w > (1<<26)/h {
		return errors.New("invalid or oversized Wayland buffer")
	}
	size := render.PixelCapacity(len(b.data), 4*w*h)
	if b.id != 0 {
		c.destroy(b.id, 0) // wl_buffer.destroy, only after release
		if b.pool != 0 && len(b.data) == size {
			// Geometry is immutable, but the released view's mapping
			// can back a new wl_buffer without another memfd transfer.
			return c.createView(b, w, h)
		}
		if b.pool != 0 {
			c.destroy(b.pool, 1)
		}
		b.unmap()
	}
	if err := c.createPool(b, size); err != nil {
		return err
	}
	return c.createView(b, w, h)
}

// Icons need one view only, so release their pool immediately.
func (c *client) allocate(b *buffer, w, h int) error {
	if w <= 0 || h <= 0 || w > (1<<26)/h {
		return errors.New("invalid or oversized Wayland buffer")
	}
	if err := c.createPool(b, w*h*4); err != nil {
		return err
	}
	if err := c.createView(b, w, h); err != nil {
		return err
	}
	c.destroy(b.pool, 1)
	b.pool = 0
	if c.err != nil {
		b.unmap()
	}
	return c.err
}

func (c *client) createPool(b *buffer, size int) error {
	fd, err := unix.MemfdCreate("goi", unix.MFD_CLOEXEC)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if err = unix.Ftruncate(fd, int64(size)); err != nil {
		return err
	}
	data, err := unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return err
	}
	*b = buffer{pool: c.id(), data: data, rgba: c.rgba}
	c.request(fd, c.shm, 0, b.pool, size)
	if c.err != nil {
		b.unmap()
	}
	return c.err
}

func (c *client) createView(b *buffer, w, h int) error {
	b.id, b.width, b.height = c.id(), w, h
	b.stale = image.Rect(0, 0, w, h)
	var format uint32
	if b.rgba {
		format = shmABGR8888
	}
	c.send(b.pool, 0, b.id, 0, w, h, w*4, format)
	if c.err != nil {
		b.unmap()
	}
	return c.err
}

func (b *buffer) copyPixels(src *image.RGBA) {
	b.copyRegion(src, image.Rect(0, 0, b.width, b.height))
}

func (b *buffer) copyRegion(src *image.RGBA, rect image.Rectangle) {
	if rect.Empty() {
		return
	}
	// image.RGBA and wl_shm ARGB8888 both use premultiplied alpha.
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		row := src.Pix[y*src.Stride+rect.Min.X*4:][:rect.Dx()*4]
		dst := b.data[(y*b.width+rect.Min.X)*4:][:len(row)]
		if b.rgba {
			copy(dst, row)
			continue
		}
		render.CopyBGRA(dst, row)
	}
}

func (c *client) setIcon(icon image.Image) error {
	rect := icon.Bounds()
	if rect.Dx() != rect.Dy() || rect.Empty() || rect.Dx() > 1024 {
		return errors.New("Wayland icon must be square and 1–1024 pixels wide")
	}
	var b buffer
	if err := c.allocate(&b, rect.Dx(), rect.Dy()); err != nil {
		return err
	}
	defer b.unmap()
	rgba := image.NewRGBA(rect)
	draw.Draw(rgba, rect, icon, rect.Min, draw.Src)
	b.copyPixels(rgba)
	id := c.id()
	c.send(c.icons, 1, id) // create_icon
	c.send(id, 2, b.id, 1) // add_buffer at scale 1
	c.send(c.icons, 2, c.top, id)
	c.destroy(id, 0) // icon must be destroyed before its buffer
	c.destroy(b.id, 0)
	return c.err
}
