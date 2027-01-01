//go:build !android && !sdl3 && (goiwayland || !goix11)

package wayland

import (
	"errors"
	"fmt"
	"image"
	"io"
	"slices"
	"sync/atomic"
	"time"

	"github.com/loissascha/goi/internal/backend/linuxui"
	"github.com/loissascha/goi/internal/layercfg"
	"golang.org/x/sys/unix"
)

// Layers owns a single display connection. Only the owner calls these
// methods; the renderer borrows the wire exclusively during present.
type Layers struct {
	*client
	source                        *appSource
	views                         []*View
	pointerView, keyView, imeView *View
}

type View struct {
	OnKey func(string) bool
	*client
	owner          *Layers
	config         layercfg.Config
	outputID       uint32
	parent         *View
	popup          uint32
	grab           bool
	optional       bool
	serial         uint32
	deadline, last time.Time
	wake           atomic.Bool
	run            chan *buffer
	result         chan error
	finish         func()
}

func OpenLayers() (*Layers, error) {
	c, err := discover()
	if err != nil {
		return nil, err
	}
	fd, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
	if err != nil {
		c.close()
		return nil, err
	}
	c.repeat.client = c
	return &Layers{client: c, source: &appSource{fd: fd, c: c, dispatch: func() bool { return false }}}, nil
}
func (d *Layers) Close() {
	for len(d.views) > 0 {
		d.views[len(d.views)-1].Close()
	}
	unix.Close(d.source.fd)
	d.client.close()
}
func (d *Layers) Wake()                      { d.source.wake() }
func (d *Layers) Version() uint32            { return d.discovery.version }
func (d *Layers) Outputs() []layercfg.Output { return d.snapshot() }

// The worker owns its EGL context for its whole lifetime. Startup, frames
// and teardown all rendezvous with the owner, including startup failures.
func (v *View) start(options, draw any, transparent bool) error {
	v.run = make(chan *buffer)
	v.result = make(chan error)
	go func() {
		host := func(o Options, fn func(Frame) (*image.RGBA, bool, error)) error {
			v.geometry = o
			o.SetWake(func() {
				if !v.wake.Swap(true) {
					v.owner.Wake()
				}
			})
			defer o.SetWake(nil)
			v.result <- nil
			for b := range v.run {
				v.result <- v.present(b, fn)
			}
			return nil
		}
		v.result <- linuxui.RunUI(host, options, draw, transparent)
	}()
	return <-v.result
}

func (d *Layers) outputFor(o layercfg.Config) (uint32, error) {
	if o.OutputID == 0 && o.Output == "" {
		return 0, nil
	}
	for id, q := range d.outputs {
		if o.OutputID != 0 && q.name == o.OutputID || o.Output != "" && q.info.current.Name == o.Output {
			return id, nil
		}
	}
	return 0, layercfg.Missing
}

func (d *Layers) Open(o layercfg.Config, parent *View, anchor image.Rectangle, grab bool, options, draw any, transparent bool, finish func()) (*View, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	if o.Keyboard == 2 && d.Version() < 4 {
		return nil, layercfg.Feature
	}
	id, err := d.outputFor(o)
	if err != nil {
		return nil, err
	}
	if parent != nil {
		if d.wm == 0 {
			return nil, layercfg.Feature
		}
		if parent.closed || !parent.configured || anchor.Empty() || !anchor.In(image.Rect(0, 0, parent.frame.Width, parent.frame.Height)) || o.Width == 0 || o.Height == 0 {
			return nil, layercfg.Invalid
		}
		if grab && (parent.serial == 0 || d.seat == 0 || parent.parent != nil && !parent.grab) {
			return nil, layercfg.Feature
		}
		for _, other := range d.views {
			if other.parent == parent || grab && other.grab && other != parent && !parent.descendsFrom(other) {
				return nil, layercfg.Invalid
			}
		}
	}
	c := &client{wire: d.wire, shm: d.shm, rgba: d.rgba, compositorVersion: d.compositorVersion,
		frame: Frame{Backend: "goiwayland", Scale: 1, Width: o.Width, Height: o.Height}}
	v := &View{client: c, owner: d, parent: parent, grab: grab, config: o, outputID: id, finish: finish}
	c.frame.Damage = func(r image.Rectangle) { c.damage = r }
	c.frame.SetCursor = func(shape Cursor) {
		if d.pointerView == v {
			d.setCursor(shape)
		}
	}
	c.frame.Copy = d.clipboard.copyText
	c.frame.Paste = d.clipboard.paste
	c.frame.TextInput = func(id string, password, multi bool, caret [4]int) {
		if d.imeView == v {
			d.updateIME(id, password, multi, caret)
		}
	}
	if err = v.start(options, draw, transparent); err != nil {
		return nil, err
	}
	d.views = append(d.views, v)
	c.surface = c.id()
	c.send(d.compositor, 0, c.surface)
	c.bindScale(d.client)
	if parent == nil {
		c.shell = c.id()
		c.send(d.discovery.manager, 0, c.shell, c.surface, id, uint32(o.Layer), o.Namespace)
		v.properties(o)
	} else {
		v.createPopup(anchor)
		v.region(o.InputRegion)
	}
	c.send(c.surface, 6)
	v.deadline = time.Now().Add(startupTimeout)
	return v, c.err
}

func (v *View) descendsFrom(ancestor *View) bool {
	for p := v.parent; p != nil; p = p.parent {
		if p == ancestor {
			return true
		}
	}
	return false
}

func (v *View) region(rects []image.Rectangle) {
	var id uint32
	if rects != nil {
		id = v.id()
		v.send(v.owner.compositor, 1, id)
		for _, r := range rects {
			v.send(id, 1, r.Min.X, r.Min.Y, r.Dx(), r.Dy())
		}
	}
	v.send(v.surface, 5, id)
	if id != 0 {
		v.destroy(id, 0)
	}
}
func (v *View) properties(o layercfg.Config) {
	v.send(v.shell, 0, o.Width, o.Height)
	v.send(v.shell, 1, uint32(o.Anchor))
	v.send(v.shell, 2, o.ExclusiveZone)
	m := o.Margins
	v.send(v.shell, 3, m.Top, m.Right, m.Bottom, m.Left)
	v.send(v.shell, 4, uint32(o.Keyboard))
	v.region(o.InputRegion)
}
func (v *View) Update(o layercfg.Config) error {
	if err := o.Validate(); err != nil {
		return err
	}
	if v.closed || v.parent != nil || v.config.Namespace != o.Namespace || v.config.OutputID != o.OutputID || v.config.Output != o.Output {
		return layercfg.Invalid
	}
	if o.Keyboard == 2 && v.owner.Version() < 4 {
		return layercfg.Feature
	}
	if o.Layer != v.config.Layer {
		if v.owner.Version() < 2 {
			return layercfg.Feature
		}
		v.send(v.shell, 8, uint32(o.Layer))
	}
	v.properties(o)
	v.config = o
	v.send(v.surface, 6)
	return v.err
}
func (v *View) Redraw() { v.pacer.Wake() }

func (v *View) SetInputRegion(region []image.Rectangle) error {
	if v.closed {
		return nil
	}
	v.region(region)
	v.send(v.surface, 6)
	return v.err
}

// xdg_positioner uses cardinal edges and corners, not a bitmask. For
// start/end, grow toward the opposite edge along the alignment axis.
func position(p layercfg.Placement) (anchor, gravity, adjust uint32) {
	edges := [4][3]uint32{{2, 6, 8}, {1, 5, 7}, {3, 5, 6}, {4, 7, 8}}
	anchor = edges[p.Side][p.Align]
	opposite := [3]int{0, 2, 1}
	gravity = edges[p.Side][opposite[p.Align]]
	adjust = 11 // slide X/Y, flip Y
	if p.Side >= 2 {
		adjust = 7 // slide X/Y, flip X
	}
	return
}

func (v *View) createPopup(anchor image.Rectangle) {
	d, p := v.owner, v.parent
	pos := v.id()
	v.send(d.wm, 1, pos)
	v.send(pos, 1, v.config.Width, v.config.Height)
	v.send(pos, 2, anchor.Min.X, anchor.Min.Y, anchor.Dx(), anchor.Dy())
	a, g, adjust := position(v.config.Placement)
	v.send(pos, 3, a)
	v.send(pos, 4, g)
	v.send(pos, 5, adjust)
	if off := v.config.Placement.Offset; off != (image.Point{}) {
		v.send(pos, 6, off.X, off.Y)
	}
	if d.discovery.wmVersion >= 3 {
		v.send(pos, 7)
	} // reactive
	v.shell = v.id()
	v.send(d.wm, 2, v.shell, v.surface)
	v.popup = v.id()
	var parent uint32
	if p.popup != 0 {
		parent = p.shell
	}
	v.send(v.shell, 2, v.popup, parent, pos)
	if parent == 0 {
		v.send(p.shell, 5, v.popup)
	}
	if v.grab {
		d.repeat.stop()
		v.send(v.popup, 1, d.seat, p.serial)
		p.serial = 0
	}
	v.destroy(pos, 0)
}

func (v *View) Close() {
	if v.surface == 0 {
		return
	}
	d := v.owner
	for _, child := range d.views {
		if child.parent == v {
			child.Close()
			break
		}
	}
	d.views = slices.DeleteFunc(d.views, func(other *View) bool { return v == other })
	if d.pointerView == v {
		d.pointerView = nil
		d.inside = false
		d.clipboard.press = 0
	}
	if d.keyView == v {
		d.keyView = nil
		d.keyboardLost()
	}
	if d.imeView == v {
		d.imeView = nil
		d.ime.entered = false
		d.ime.target = ""
	}
	if v.popup != 0 {
		if v.grab {
			d.repeat.stop()
			d.clipboard.read.close()
		}
		v.destroy(v.popup, 0)
		v.destroy(v.shell, 0)
	} else {
		v.destroy(v.shell, 7)
	}
	if v.fractional != 0 {
		v.destroy(v.fractional, 0)
		v.destroy(v.viewport, 0)
	}
	v.destroy(v.surface, 0)
	if v.callback != 0 {
		v.retire(v.callback)
	}
	v.surface = 0
	v.closed = true
	for i := range v.buffers {
		b := &v.buffers[i]
		if b.id != 0 {
			v.destroy(b.id, 0)
		}
		if b.pool != 0 {
			v.destroy(b.pool, 1)
		}
		b.unmap()
	}
	close(v.run)
	<-v.result
	if v.finish != nil {
		v.finish()
	}
}

func (v *View) configure(op uint32, m message) error {
	if v.popup != 0 {
		if op != 0 || len(m) != 4 {
			return io.ErrUnexpectedEOF
		}
		v.send(v.shell, 4, m.word(0))
	} else {
		if op == 1 {
			v.closed = true
			return nil
		}
		if op != 0 || len(m) != 12 {
			return io.ErrUnexpectedEOF
		}
		v.send(v.shell, 6, m.word(0))
		v.frame.Width, v.frame.Height = int(m.word(1)), int(m.word(2))
		if v.frame.Width == 0 {
			v.frame.Width = max(1, v.config.Width)
		}
		if v.frame.Height == 0 {
			v.frame.Height = max(1, v.config.Height)
		}
	}
	v.configured, v.forcePresent = true, true
	return v.err
}

func (d *Layers) bySurface(id uint32) *View {
	for _, v := range d.views {
		if v.surface == id {
			return v
		}
	}
	return nil
}

func (d *Layers) route(id, op uint32, m message) error {
	if id == 0 || d.retired[id] {
		return d.dispatch(id, op, m)
	}
	for _, v := range d.views {
		switch id {
		case v.shell:
			return v.configure(op, m)
		case v.popup:
			if op == 1 {
				v.closed = true
			}
			if op == 0 {
				if len(m) != 16 {
					return io.ErrUnexpectedEOF
				}
				v.frame.Width, v.frame.Height = int(m.word(2)), int(m.word(3))
			}
			return nil
		case v.surface:
			if op <= 1 && len(m) == 4 {
				if v.outputs == nil {
					v.outputs = make(map[uint32]*output)
				}
				oid := m.word(0)
				if q := d.outputs[oid]; op == 0 && q != nil {
					v.outputs[oid] = &output{inside: true, scale: q.scale}
				} else {
					delete(v.outputs, oid)
				}
				v.outputScale()
				return nil
			}
			return v.dispatch(id, op, m)
		case v.fractional, v.callback, v.buffers[0].id, v.buffers[1].id:
			return v.dispatch(id, op, m)
		}
	}
	target := d.keyView
	switch id {
	case d.pointer:
		if op == 0 && len(m) >= 8 {
			d.pointerView = d.bySurface(m.word(1))
		}
		target = d.pointerView
		if target != nil && op == 3 && len(m) == 16 && m.word(3) != 0 {
			target.serial = m.word(0)
		}
	case d.keyboard:
		if op == 1 && len(m) >= 8 {
			d.keyView = d.bySurface(m.word(1))
			target = d.keyView
		}
		if target != nil {
			if op == 1 || op == 2 {
				target.frame.State.Focused = op == 1
				target.Redraw()
			}
			if op == 3 && len(m) == 16 && m.word(3) != 0 {
				target.serial = m.word(0)
			}
		}
	case d.ime.id:
		if op == 0 && len(m) >= 4 {
			d.imeView = d.bySurface(m.word(0))
		}
		target = d.imeView
	}
	if id == d.ime.id && op == 0 && target != nil {
		d.surface = target.surface
	}
	oldCaps := d.capabilities
	err := d.dispatch(id, op, m)
	d.surface = 0
	if id == d.pointer && op == 1 {
		d.pointerView = nil
	}
	if id == d.keyboard && op == 2 {
		d.keyView = nil
	}
	if id == d.ime.id && op == 1 {
		d.imeView = nil
	}
	if err != nil {
		return err
	}
	if lost := oldCaps &^ d.capabilities; lost != 0 {
		// Seat removal can cancel a drag on a different surface from
		// the focused editor. Route both cancellation events separately.
		for _, e := range d.frame.Events {
			to := d.keyView
			if e.Kind == Leave {
				to = d.pointerView
			}
			if to != nil {
				if err := to.enqueue(e); err != nil {
					return err
				}
			}
		}
		d.frame.Events = d.frame.Events[:0]
		if lost&hasPointer != 0 {
			d.pointerView = nil
		}
		if lost&hasKeyboard != 0 {
			if d.keyView != nil {
				d.keyView.frame.State.Focused = false
			}
			d.keyView, d.imeView = nil, nil
		}
		for _, v := range d.views {
			v.serial = 0
		}
	}
	return d.deliver(target)
}

func (d *Layers) deliver(v *View) error {
	if v != nil {
		for _, e := range d.frame.Events {
			// Some compositors retain keyboard focus on the layer during
			// a popup grab. Route its keys to the deepest grabbed child.
			target := v
			if e.Kind == Key || e.Kind == linuxui.KeyRelease || e.Kind == linuxui.Modifiers || e.Kind == Paste {
				for _, child := range d.views {
					if child.parent == target && child.grab && !child.closed {
						target = child
					}
				}
				if e.Kind == Key && target != v {
					target.serial = v.serial
				}
			}
			if e.Kind == Key && target.OnKey != nil {
				var k string
				switch e.Sym {
				case 0xff1b:
					k = "Escape"
				case 0xff0d, 0xff8d:
					k = "Enter"
				case 0xff52:
					k = "Up"
				case 0xff54:
					k = "Down"
				}
				if k != "" && target.OnKey(k) {
					target.Redraw()
					continue
				}
			}
			if err := target.enqueue(e); err != nil {
				return err
			}
		}
		if d.forcePresent {
			v.Redraw()
		}
	}
	d.forcePresent = false
	clear(d.frame.Events)
	d.frame.Events = d.frame.Events[:0]
	return nil
}

func (d *Layers) syncOutputs() {
	for _, v := range d.views {
		if v.outputID != 0 && d.outputs[v.outputID] == nil {
			v.closed = true
		}
		for id, o := range v.outputs {
			if q := d.outputs[id]; q != nil {
				o.scale = q.scale
			} else {
				delete(v.outputs, id)
			}
		}
		v.outputScale()
	}
}

// OptionalPopup lets a tooltip fall back inline on compositors that expose
// xdg-shell but never configure popups attached to a layer.
func (v *View) OptionalPopup() {
	v.optional = true
	v.deadline = time.Now().Add(500 * time.Millisecond)
}

func (v *View) step(now time.Time) (time.Time, error) {
	if v.wake.Swap(false) {
		if v.geometry.Dispatch() {
			v.closed = true
			return time.Time{}, nil
		}
		v.Redraw()
	}
	if !v.configured {
		if !now.Before(v.deadline) {
			if v.optional {
				v.closed = true
				return time.Time{}, nil
			}
			return time.Time{}, errors.New("layer surface configure timeout")
		}
		return v.deadline, nil
	}
	at := v.nextFrame(v.last)
	b := v.readyBuffer()
	if b == nil || v.pacer.Sleeping(&v.geometry) {
		return time.Time{}, nil
	}
	if now.Before(at) {
		return at, nil
	}
	v.run <- b
	v.last = now
	return time.Time{}, <-v.result
}

func (d *Layers) Run(dispatch func() (bool, error), outputs func([]layercfg.Output)) error {
	defer d.source.attachClipboard()()
	watches := newWatchSet([]eventSource{d.source, &d.repeat, &d.clipboard.read, &d.clipboard.write, &d.clipboard.drop, &d.clipboard.desktop})
	d.discovery.changed = true
	for {
		var wake time.Time
		for i := range eventBatch {
			id, op, m, err := d.receive()
			if err == unix.EAGAIN {
				break
			}
			if err != nil {
				return fmt.Errorf("%w: %w", layercfg.Disconnected, err)
			}
			if err = d.route(id, op, m); err != nil {
				return fmt.Errorf("layer object %d event %d: %w", id, op, err)
			}
			if i == eventBatch-1 {
				wake = time.Now()
			}
		}
		if d.discovery.changed {
			d.discovery.changed = false
			d.syncOutputs()
			outputs(d.snapshot())
		}
		if stop, err := dispatch(); stop || err != nil {
			return err
		}
		for i := 0; i < len(d.views); {
			v := d.views[i]
			if !v.closed {
				at, err := v.step(time.Now())
				if err != nil {
					return err
				}
				if !at.IsZero() && (wake.IsZero() || at.Before(wake)) {
					wake = at
				}
			}
			if v.closed {
				v.Close()
			} else {
				i++
			}
		}
		if err := watches.service(d.wire, wake); err != nil {
			return err
		}
		if err := d.deliver(d.keyView); err != nil {
			return err
		}
	}
}
