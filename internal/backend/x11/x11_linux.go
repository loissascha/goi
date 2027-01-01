//go:build !android && !sdl3 && (goix11 || !goiwayland)

// Package x11 runs an independent X11 connection per window.
package x11

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/screensaver"
	x "github.com/jezek/xgb/xproto"
	ui "github.com/loissascha/goi/internal/backend/linuxui"
)

type client struct {
	origin             *x.TranslateCoordinatesReply
	ime                fcitx
	source             dragSource
	pressTime          x.Timestamp
	logical            ui.Options
	conn               *xgb.Conn
	screen             *x.ScreenInfo
	win                x.Window
	gc                 x.Gcontext
	atoms              map[string]x.Atom
	opts               ui.Options
	frame              ui.Frame
	mapped, closed     bool
	idleChecked        bool
	idleSupported      bool
	inhibited          bool
	pacer              ui.Pacer
	damage, exposed    image.Rectangle
	buffer             buffer
	keys               keyboard
	tablet             tablet
	cursors            map[ui.Cursor]x.Cursor
	cursor             ui.Cursor
	rootX, rootY       int16
	clipboard, target  string
	offer              map[x.Atom][]byte
	keyTime, pasteTime x.Timestamp
	pasteDeadline      time.Time
	pasteType          x.Atom
	incoming           []byte
	outgoing           transfer
	dropSource         x.Window
	dropAccepted       bool
	dropTime           x.Timestamp
	dropDeadline       time.Time
}

type drawFrame func(ui.Frame) (*image.RGBA, bool, error)

// MIT-SCREEN-SAVER covers server blanking even without a session bus.
// Desktop lock screens can run independent timers, so also use D-Bus.
func (c *client) inhibitIdle(active bool) {
	active = active && c.mapped
	if active == c.inhibited {
		return
	}
	c.inhibited = active
	if !c.idleChecked {
		c.idleChecked = true
		const ext = "MIT-SCREEN-SAVER"
		info, err := x.QueryExtension(c.conn, uint16(len(ext)), ext).Reply()
		if err != nil || !info.Present {
			return
		}
		// We never select extension events. Register just the connection's
		// opcode; screensaver.Init would mutate global XGB event tables.
		c.conn.ExtLock.Lock()
		c.conn.Extensions[ext] = info.MajorOpcode
		c.conn.ExtLock.Unlock()
		v, err := screensaver.QueryVersion(c.conn, 1, 1).Reply()
		c.idleSupported = err == nil && (v.ServerMajorVersion > 1 || v.ServerMajorVersion == 1 && v.ServerMinorVersion >= 1)
	}
	if c.idleSupported {
		var suspend uint32
		if active {
			suspend = 1
		}
		screensaver.Suspend(c.conn, suspend)
	}
}

var activeWindows atomic.Int32

// Active identifies the selected display when both environment variables
// are set but the Wayland socket was unavailable.
func Active() bool { return activeWindows.Load() > 0 }

func Run(o ui.Options, draw drawFrame) error {
	conn, err := xgb.NewConn()
	if err != nil {
		return fmt.Errorf("connect to X display: %w", err)
	}
	c := client{conn: conn, screen: x.Setup(conn).DefaultScreen(conn), opts: o}
	// Finish extension registration before subscribing to events. Hold a
	// read lock until XGB stops decoding, including during window teardown.
	if err := c.buffer.init(conn, c.screen); err != nil {
		conn.Close()
		return err
	}
	extensionLock.RLock()
	defer extensionLock.RUnlock()
	// Drain XGB even during synchronous requests: replies and events share
	// one socket, so a full event channel can otherwise block a reply.
	q := &queue{ready: make(chan struct{}, 1), done: make(chan struct{})}
	go q.read(conn)
	defer func() {
		c.keys.xkb.close()
		if c.keys.lib != 0 {
			purego.Dlclose(c.keys.lib)
		}
		c.buffer.close(conn)
		conn.Close()
		<-q.done
	}()
	if err := c.open(); err != nil {
		return err
	}
	wake := make(chan struct{}, 1)
	if o.SetWake != nil {
		o.SetWake(func() {
			select {
			case wake <- struct{}{}:
			default:
			}
		})
		defer o.SetWake(nil)
	}
	activeWindows.Add(1)
	defer activeWindows.Add(-1)
	return c.loop(q, wake, draw)
}

type queue struct {
	sync.Mutex
	samples     atomic.Bool
	events      []xgb.Event
	err         error
	ready, done chan struct{}
}

func (q *queue) read(conn *xgb.Conn) {
	defer close(q.done)
	for {
		e, err := conn.WaitForEvent()
		q.Lock()
		if q.err == nil {
			switch {
			case err != nil:
				q.err = err
			case e == nil:
				q.err = errors.New("X display disconnected")
			case len(q.events) >= 16384:
				q.err = errors.New("X event queue full")
			default:
				if _, ok := e.(x.MotionNotifyEvent); ok && len(q.events) > 0 && (len(q.events) >= 4096 || !q.samples.Load()) {
					if _, ok := q.events[len(q.events)-1].(x.MotionNotifyEvent); ok {
						q.events = q.events[:len(q.events)-1]
					}
				}
				q.events = append(q.events, e)
			}
		}
		q.Unlock()
		select {
		case q.ready <- struct{}{}:
		default:
		}
		if e == nil && err == nil {
			return
		}
	}
}

func (c *client) loop(q *queue, wake <-chan struct{}, draw drawFrame) error {
	defer c.ime.close()
	var last time.Time
	var batch []xgb.Event
	timer := time.NewTimer(0)
	defer timer.Stop()
	const interval = time.Second / 60
	for !c.closed {
		c.expireTransfers(time.Now())
		var tick <-chan time.Time
		var next time.Time
		if c.mapped && !c.buffer.busy && c.frame.Height > c.frame.BarHeight && !c.pacer.Sleeping(&c.opts) {
			next = c.pacer.Next(last, &c.opts, interval)
			if time.Until(next) <= 0 {
				last = time.Now()
				if err := c.draw(draw); err != nil || c.closed {
					return err
				}
				if c.opts.WantSamples != nil {
					q.samples.Store(c.opts.WantSamples())
				}
				if c.buffer.busy || c.pacer.Sleeping(&c.opts) {
					next = time.Time{}
				} else {
					next = c.pacer.Next(last, &c.opts, interval)
				}
			}
		}
		for _, deadline := range []time.Time{c.pasteDeadline, c.dropDeadline, c.outgoing.deadline, c.source.deadline} {
			if !deadline.IsZero() && (next.IsZero() || deadline.Before(next)) {
				next = deadline
			}
		}
		if !next.IsZero() {
			timer.Reset(time.Until(next))
			tick = timer.C
		}
		select {
		case <-tick:
		case signal := <-c.ime.signals:
			if signal == nil {
				c.ime.close()
			} else {
				c.imeSignal(signal)
			}
			c.pacer.Wake()
		case <-wake:
			c.closed = c.opts.Dispatch()
			c.pacer.Wake()
		case <-q.ready:
			q.Lock()
			batch, q.events = q.events, batch[:0]
			err := q.err
			q.Unlock()
			if err != nil {
				return err
			}
			for _, e := range batch {
				if err := c.event(e); err != nil {
					return err
				}
				if c.closed {
					return nil
				}
				if len(c.frame.Events) > 16384 {
					return errors.New("X input queue full")
				}
			}
			clear(batch)
		}
	}
	return nil
}

func (c *client) draw(draw drawFrame) error {
	f := &c.frame
	c.damage = image.Rect(0, 0, f.Width, f.Height)
	c.updateTablet()
	pixels, closed, err := draw(*f)
	clear(f.Events)
	f.Events = f.Events[:0]
	c.closed = closed
	if err != nil || closed {
		return err
	}
	bounds := image.Rect(0, 0, f.Width, f.Height)
	if c.opts.ReadPixels == nil && (pixels == nil || pixels.Bounds() != bounds) {
		return errors.New("invalid X11 frame dimensions")
	}
	c.pacer.Presented(!c.damage.Empty())
	dirty := c.damage.Union(c.exposed).Intersect(bounds)
	c.exposed = image.Rectangle{}
	if dirty.Empty() {
		return nil
	}
	return c.present(pixels, dirty)
}
