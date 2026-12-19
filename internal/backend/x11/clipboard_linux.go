//go:build !android && !sdl3 && !gogpu && (goix11 || !goiwayland)

package x11

import (
	"context"
	"errors"
	"time"

	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
	"github.com/loissascha/goi/internal/fileuri"
)

var ErrNoFormat = errors.New("X11 clipboard format unavailable")
var errSelectionData = errors.New("invalid or oversized X11 clipboard data")

// Clipboard uses an unmapped window on its own connection. A worker can
// read from a Goi window without blocking that window's selection loop.
// Writes keep serving a snapshot until another client claims CLIPBOARD.
func Clipboard(ctx context.Context, mime string, write bool, data []byte, limit int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	extensionLock.RLock()
	conn, err := xgb.NewConn()
	if err != nil {
		extensionLock.RUnlock()
		return nil, err
	}
	q := &queue{ready: make(chan struct{}, 1), done: make(chan struct{})}
	go func() {
		defer extensionLock.RUnlock()
		q.read(conn)
	}()
	owned := false
	defer func() {
		if !owned {
			conn.Close()
			<-q.done
		}
	}()
	setup := x.Setup(conn)
	c := &client{conn: conn, screen: setup.DefaultScreen(conn), atoms: make(map[string]x.Atom)}
	c.buffer.maxWords = int(setup.MaximumRequestLength)
	c.win, err = x.NewWindowId(conn)
	if err != nil {
		return nil, err
	}
	if err = x.CreateWindowChecked(conn, c.screen.RootDepth, c.win, c.screen.Root, 0, 0, 1, 1, 0, x.WindowClassInputOutput, c.screen.RootVisual, x.CwEventMask, []uint32{x.EventMaskPropertyChange}).Check(); err != nil {
		return nil, err
	}
	for _, name := range []string{"CLIPBOARD", "TARGETS", "GOI_PASTE", "INCR", "UTF8_STRING", "text/plain", "text/plain;charset=utf-8", "text/uri-list", "image/png", fileuri.GNOME} {
		r, err := x.InternAtom(conn, false, uint16(len(name)), name).Reply()
		if err != nil {
			return nil, err
		}
		c.atoms[name] = r.Atom
	}
	targets := []x.Atom{c.atoms[mime]}
	if targets[0] == 0 {
		return nil, ErrNoFormat
	}
	if mime == "text/plain;charset=utf-8" {
		targets = []x.Atom{c.atoms["UTF8_STRING"], targets[0], c.atoms["text/plain"]}
	} else if mime == "text/uri-list" && !write {
		targets = append(targets, c.atoms[fileuri.GNOME])
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if write {
		if len(data) > limit {
			return nil, errSelectionData
		}
		c.offer = make(map[x.Atom][]byte)
		for _, target := range targets {
			c.offer[target] = data
		}
		if mime == "text/uri-list" && len(data) <= limit-5 {
			c.offer[c.atoms[fileuri.GNOME]] = fileuri.GNOMECopy(data)
		}
		if !c.claim() {
			return nil, errors.New("could not claim X11 clipboard")
		}
		owned = true
		go c.serveClipboard(q)
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, selectionTimeout)
	defer cancel()
	for _, target := range targets {
		c.pasteType = target
		x.ConvertSelection(conn, c.win, c.atoms["CLIPBOARD"], target, c.atoms["GOI_PASTE"], x.TimeCurrentTime)
		b, err := c.awaitSelection(ctx, q, limit)
		if err != ErrNoFormat {
			return b, err
		}
	}
	return nil, ErrNoFormat
}

func (q *queue) take() ([]xgb.Event, error) {
	q.Lock()
	defer q.Unlock()
	events := q.events
	q.events = nil
	return events, q.err
}

func (c *client) awaitSelection(ctx context.Context, q *queue, limit int) ([]byte, error) {
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-q.ready:
			events, err := q.take()
			if err != nil {
				return nil, err
			}
			for _, event := range events {
				switch e := event.(type) {
				case x.SelectionNotifyEvent:
					if c.incoming != nil || e.Requestor != c.win || e.Selection != c.atoms["CLIPBOARD"] || e.Target != c.pasteType {
						continue
					}
					if e.Property == 0 {
						return nil, ErrNoFormat
					}
					if e.Property != c.atoms["GOI_PASTE"] {
						return nil, errSelectionData
					}
				case x.PropertyNotifyEvent:
					if c.incoming == nil || e.State != x.PropertyNewValue || e.Window != c.win || e.Atom != c.atoms["GOI_PASTE"] {
						continue
					}
				default:
					continue
				}
				data, done, err := c.readSelection(limit)
				if done || err != nil {
					return data, err
				}
			}
		}
	}
}

func (c *client) serveClipboard(q *queue) {
	defer c.conn.Close()
	timer := time.NewTimer(selectionTimeout)
	defer timer.Stop()
	for {
		var timeout <-chan time.Time
		if !c.outgoing.deadline.IsZero() {
			timer.Reset(time.Until(c.outgoing.deadline))
			timeout = timer.C
		}
		select {
		case <-timeout:
			c.stopSending()
		case <-q.ready:
			events, err := q.take()
			if err != nil {
				return
			}
			for _, event := range events {
				switch e := event.(type) {
				case x.SelectionClearEvent:
					if e.Selection == c.atoms["CLIPBOARD"] {
						return
					}
				case x.SelectionRequestEvent:
					if e.Owner == c.win {
						c.serve(e)
					}
				case x.PropertyNotifyEvent:
					if e.State == x.PropertyDelete && e.Window == c.outgoing.window && e.Atom == c.outgoing.property {
						c.sendChunk()
					}
				}
			}
		}
	}
}
