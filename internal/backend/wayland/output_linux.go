//go:build !android && !sdl3 && (goiwayland || !goix11)

package wayland

import "errors"

type output struct {
	info           *metadata
	name, version  uint32
	inside         bool
	scale, pending int
}

func (c *client) outputEvent(o *output, op uint32, m message) error {
	if o.info != nil {
		if err := c.outputMetadata(o, op, m, false); err != nil {
			return err
		}
	}
	switch op {
	case 3: // scale, applied atomically at wl_output.done
		if len(m) != 4 || m.word(0) < 1 || m.word(0) > 64 {
			return errors.New("invalid Wayland output scale")
		}
		o.pending = int(m.word(0))
	case 2:
		if o.pending != 0 {
			o.scale = o.pending
			c.outputScale()
		}
	}
	return nil
}

// Before wl_surface.preferred_buffer_scale, use the largest integer
// scale of the outputs intersecting the surface. Keep it while unmapped.
func (c *client) outputScale() {
	if c.preferred || c.compositorVersion < 3 {
		return
	}
	scale := 0
	for _, o := range c.outputs {
		if o.inside {
			scale = max(scale, o.scale)
		}
	}
	if scale != 0 && scale != c.pendingScale {
		c.pendingScale = scale
		c.forcePresent = true
		c.pacer.Wake()
	}
}
