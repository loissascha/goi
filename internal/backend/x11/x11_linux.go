//go:build goix11 && !sdl3

// Package x11 implements Goi's single-window X11 backend.
package x11

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
	ui "github.com/loissascha/goi/internal/backend/linuxui"
)

type client struct {
	conn                   *xgb.Conn
	screen                 *x.ScreenInfo
	win                    x.Window
	gc                     x.Gcontext
	atoms                  map[string]x.Atom
	opts                   ui.Options
	frame                  ui.Frame
	mapped, closed, active bool
	damage, exposed        image.Rectangle
	buffer                 buffer
	keys                   keyboard
	cursors                map[ui.Cursor]x.Cursor
	cursor                 ui.Cursor
	rootX, rootY           int16
	clipboard, target      string
	keyTime, pasteTime     x.Timestamp
	pasteDeadline          time.Time
	pasteType              x.Atom
	incoming               []byte
	outgoing               transfer
	dropSource             x.Window
	dropAccepted           bool
	dropTime               x.Timestamp
	dropDeadline           time.Time
}

type drawFrame func(ui.Frame) (*image.RGBA, bool, error)

func Run(o ui.Options, draw drawFrame) error {
	conn, err := xgb.NewConn()
	if err != nil {
		return fmt.Errorf("connect to X display: %w", err)
	}
	c := client{conn: conn, screen: x.Setup(conn).DefaultScreen(conn), opts: o}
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
	return c.loop(q, wake, draw)
}

type queue struct {
	sync.Mutex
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
				if _, ok := e.(x.MotionNotifyEvent); ok && len(q.events) > 0 {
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
	var last time.Time
	var batch []xgb.Event
	timer := time.NewTimer(0)
	defer timer.Stop()
	interval := c.opts.FrameInterval
	if interval <= 0 {
		interval = time.Second / 60
	}
	for !c.closed {
		c.expireTransfers(time.Now())
		var tick <-chan time.Time
		var next time.Time
		if c.mapped && c.frame.Height > c.frame.BarHeight {
			delay := interval
			if !c.active {
				delay = max(delay, c.opts.IdleInterval)
			}
			if time.Until(last.Add(delay)) <= 0 {
				last = time.Now()
				if err := c.draw(draw); err != nil || c.closed {
					return err
				}
				if !c.active {
					delay = max(interval, c.opts.IdleInterval)
				} else {
					delay = interval
				}
			}
			next = last.Add(delay)
		}
		for _, deadline := range []time.Time{c.pasteDeadline, c.dropDeadline, c.outgoing.deadline} {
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
		case <-wake:
			c.closed = c.opts.Dispatch()
			c.active = true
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
	pixels, closed, err := draw(*f)
	clear(f.Events)
	f.Events = f.Events[:0]
	c.closed = closed
	if err != nil || closed {
		return err
	}
	if pixels == nil || pixels.Bounds() != image.Rect(0, 0, f.Width, f.Height) {
		return errors.New("invalid X11 frame dimensions")
	}
	c.active = !c.damage.Empty()
	dirty := c.damage.Union(c.exposed).Intersect(pixels.Bounds())
	c.exposed = image.Rectangle{}
	if dirty.Empty() {
		return nil
	}
	return c.present(pixels, dirty)
}
