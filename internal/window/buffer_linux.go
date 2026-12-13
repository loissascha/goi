//go:build goiwayland && !sdl3

package window

import (
	"encoding/binary"
	"errors"
	"image"
	"image/draw"

	"golang.org/x/sys/unix"
)

type buffer struct {
	id            uint32
	width, height int
	data          []byte
	busy          bool
}

func (b *buffer) unmap() {
	if b.data != nil {
		unix.Munmap(b.data)
		*b = buffer{}
	}
}

func (c *client) prepare(b *buffer) error {
	if b.busy {
		return errors.New("Wayland buffer still in compositor use")
	}
	if c.pendingScale > 0 && c.pendingScale != c.frame.Scale {
		c.frame.Scale = c.pendingScale
		c.send(c.surface, 8, c.frame.Scale) // set_buffer_scale
	}
	f := c.frame
	if f.Scale < 1 || f.Scale > 64 || f.Width <= 0 || f.Height <= 0 || f.Width > 32768/f.Scale || f.Height > 32768/f.Scale {
		return errors.New("Wayland surface dimensions too large")
	}
	w, h := f.Width*f.Scale, f.Height*f.Scale
	if b.width == w && b.height == h {
		return nil
	}
	if b.id != 0 {
		c.destroy(b.id, 0) // wl_buffer.destroy, only after release
		b.unmap()
	}
	return c.allocate(b, w, h)
}

func (c *client) allocate(b *buffer, w, h int) error {
	if w <= 0 || h <= 0 || w > (1<<26)/h {
		return errors.New("invalid or oversized Wayland buffer")
	}
	size := w * h * 4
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
	pool := c.id()
	*b = buffer{id: c.id(), width: w, height: h, data: data}
	c.request(fd, c.shm, 0, pool, size)
	c.send(pool, 0, b.id, 0, w, h, w*4, 0) // WL_SHM_FORMAT_ARGB8888
	c.destroy(pool, 1)                     // buffer keeps the backing storage alive
	if c.err != nil {
		b.unmap()
	}
	return c.err
}

func (b *buffer) copyPixels(src *image.RGBA) {
	// image.RGBA and wl_shm ARGB8888 both use premultiplied alpha.
	for y := 0; y < b.height; y++ {
		row := src.Pix[y*src.Stride:][:b.width*4]
		dst := b.data[y*b.width*4:][:len(row)]
		for i := 0; i < len(row); i += 4 {
			binary.LittleEndian.PutUint32(dst[i:], uint32(row[i+3])<<24|uint32(row[i])<<16|uint32(row[i+1])<<8|uint32(row[i+2]))
		}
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
