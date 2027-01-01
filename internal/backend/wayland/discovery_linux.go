//go:build !android && !sdl3 && (goiwayland || !goix11)

package wayland

import (
	"cmp"
	"fmt"
	"io"
	"slices"

	"github.com/loissascha/goi/internal/layercfg"
)

type discovery struct {
	manager, version, xdg, xdgVersion, wmVersion uint32
	changed                                      bool
}
type metadata struct {
	xdg              uint32
	pending, current layercfg.Output
}

func (c *client) trackOutput(id uint32, o *output) {
	if o.info == nil {
		o.info = &metadata{pending: layercfg.Output{ID: o.name, Scale: 1}}
	}
	if c.discovery.xdg != 0 && o.info.xdg == 0 {
		o.info.xdg = c.id()
		c.send(c.discovery.xdg, 1, o.info.xdg, id)
	}
}

// wl_output.done also commits xdg-output v3; older versions have their own done.
func (c *client) outputMetadata(o *output, op uint32, m message, xdg bool) error {
	d := o.info
	p := &d.pending
	n := func(i int) int { return int(int32(m.word(i))) }
	var err error
	switch {
	case op == 2:
		if d.current != *p {
			d.current = *p
			c.discovery.changed = true
		}
	case xdg && op <= 1:
		if len(m) != 8 {
			return io.ErrUnexpectedEOF
		}
		if op == 0 {
			p.X, p.Y = n(0), n(1)
		} else {
			p.Width, p.Height = n(0), n(1)
		}
	case xdg && op == 3 || !xdg && op == 4:
		p.Name, err = m.str(0)
	case xdg && op == 4 || !xdg && op == 5:
		p.Description, err = m.str(0)
	case !xdg && op == 0:
		makeName, e := m.str(5)
		if e != nil {
			return e
		}
		model, e := m.str(6 + (len(makeName)+4)/4)
		if e != nil {
			return e
		}
		if len(m) != 32+((len(makeName)+4)&^3)+((len(model)+4)&^3) {
			return io.ErrUnexpectedEOF
		}
		p.WidthMM, p.HeightMM, p.Make, p.Model, p.Transform = max(0, n(2)), max(0, n(3)), makeName, model, n(len(m)/4-1)
	case !xdg && op == 1:
		if len(m) != 16 {
			return io.ErrUnexpectedEOF
		}
		if n(0)&1 != 0 {
			p.PixelWidth, p.PixelHeight, p.RefreshMilliHz = n(1), n(2), n(3)
		}
	case !xdg && op == 3:
		if len(m) != 4 {
			return io.ErrUnexpectedEOF
		}
		p.Scale = n(0)
	}
	return err
}

func (c *client) snapshot() []layercfg.Output {
	out := make([]layercfg.Output, 0, len(c.outputs))
	for _, o := range c.outputs {
		if o.info.current.ID != 0 {
			out = append(out, o.info.current)
		}
	}
	slices.SortFunc(out, func(a, b layercfg.Output) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

func discover() (*client, error) {
	w, err := connect()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", layercfg.Unsupported, err)
	}
	c := &client{wire: w, discovery: &discovery{}}
	c.registry = c.id()
	c.send(1, 1, c.registry)
	// First collect globals, then finish the output and shm bindings.
	for range 2 {
		if err = c.roundtrip(); err != nil {
			c.close()
			return nil, err
		}
	}
	if c.discovery.manager == 0 {
		c.close()
		return nil, layercfg.Protocol
	}
	if c.compositor == 0 || c.shm == 0 {
		c.close()
		return nil, layercfg.Feature
	}
	return c, nil
}
