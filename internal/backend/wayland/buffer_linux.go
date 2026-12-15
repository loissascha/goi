//go:build goiwayland && !sdl3

package wayland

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
	*b = buffer{id: c.id(), width: w, height: h, data: data, rgba: c.rgba, stale: image.Rect(0, 0, w, h)}
	var format uint32
	if b.rgba {
		format = shmABGR8888
	}
	c.request(fd, c.shm, 0, pool, size)
	c.send(pool, 0, b.id, 0, w, h, w*4, format)
	c.destroy(pool, 1) // buffer keeps the backing storage alive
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
		for i := 0; i < len(row); i += 4 {
			v := binary.LittleEndian.Uint32(row[i:])
			binary.LittleEndian.PutUint32(dst[i:], v&0xff00ff00|(v&0xff)<<16|(v>>16)&0xff)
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
