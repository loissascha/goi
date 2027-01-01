//go:build !android && !sdl3 && (goix11 || !goiwayland)

package x11

import (
	"image"
	"time"
	"unicode"

	"github.com/ebitengine/purego"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/shm"
	x "github.com/jezek/xgb/xproto"
	ui "github.com/loissascha/goi/internal/backend/linuxui"
)

type keyboard struct {
	xkb       xkbState
	first     x.Keycode
	mapping   *x.GetKeyboardMappingReply
	lib       uintptr
	character func(uint32) uint32
	released  x.Keycode
	time      x.Timestamp
}

func (k *keyboard) load(conn *xgb.Conn) error {
	setup := x.Setup(conn)
	k.first = setup.MinKeycode
	m, err := x.GetKeyboardMapping(conn, k.first, byte(setup.MaxKeycode-k.first+1)).Reply()
	if err != nil {
		return err
	}
	k.mapping = m
	k.xkb.load()
	if k.lib == 0 {
		k.lib, _ = purego.Dlopen("libxkbcommon.so.0", purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if k.lib != 0 {
			purego.RegisterLibFunc(&k.character, k.lib, "xkb_keysym_to_utf32")
		}
	}
	return nil
}

func (k *keyboard) key(e x.KeyPressEvent) ui.Event {
	out := ui.Event{Kind: ui.Key, Shift: e.State&x.ModMaskShift != 0, Ctrl: e.State&x.ModMaskControl != 0,
		Alt: e.State&(x.ModMask1|x.ModMask5) != 0, Super: e.State&x.ModMask4 != 0,
		Repeat: e.Detail == k.released && e.Time == k.time}
	if k.xkb.state != 0 && k.character != nil {
		out.Sym = k.xkb.lookup(e)
		out.Rune = rune(k.character(out.Sym))
		return out
	}
	n := int(k.mapping.KeysymsPerKeycode)
	start := (int(e.Detail) - int(k.first)) * n
	if n == 0 || start < 0 || start+n > len(k.mapping.Keysyms) {
		return out
	}
	syms := k.mapping.Keysyms[start : start+n]
	group := int(e.State>>13&3) * 2
	if e.State&x.ModMask5 != 0 {
		group = 4
	}
	if group >= n || syms[group] == 0 {
		group = 0
	}
	sym := syms[group]
	shift := out.Shift
	if e.State&x.ModMaskLock != 0 && unicode.IsLetter(rune(sym)) {
		shift = !shift
	}
	if shift && group+1 < n && syms[group+1] != 0 {
		sym = syms[group+1]
	}
	out.Sym = uint32(sym)
	if k.character != nil {
		out.Rune = rune(k.character(out.Sym))
	} else if sym <= 255 {
		out.Rune = rune(sym)
	} else if sym>>24 == 1 {
		out.Rune = rune(sym & 0xffffff)
	}
	return out
}

func (c *client) loadCursors() {
	c.cursors = make(map[ui.Cursor]x.Cursor)
	font, err := x.NewFontId(c.conn)
	if err != nil || x.OpenFontChecked(c.conn, font, 6, "cursor").Check() != nil {
		return
	}
	defer x.CloseFont(c.conn, font)
	for shape, glyph := range map[ui.Cursor]uint16{ui.Pointer: 60, ui.Text: 152, ui.ResizeHorizontal: 108, 27: 116, 28: 136, 29: 134, 8: 34, 16: 60, 17: 58, 13: 52, 15: 88, 6: 150} {
		id, err := x.NewCursorId(c.conn)
		if err == nil {
			x.CreateGlyphCursor(c.conn, id, font, font, glyph, glyph+1, 0, 0, 0, 65535, 65535, 65535)
			c.cursors[shape] = id
		}
	}
}

// A transparent window cursor keeps the pointer visible over other apps.
func (c *client) blankCursor() x.Cursor {
	p, err := x.NewPixmapId(c.conn)
	if err != nil || x.CreatePixmapChecked(c.conn, 1, p, x.Drawable(c.win), 1, 1).Check() != nil {
		return 0
	}
	defer x.FreePixmap(c.conn, p)
	gc, err := x.NewGcontextId(c.conn)
	if err != nil || x.CreateGCChecked(c.conn, gc, x.Drawable(p), x.GcForeground, []uint32{0}).Check() != nil {
		return 0
	}
	defer x.FreeGC(c.conn, gc)
	x.PolyFillRectangle(c.conn, x.Drawable(p), gc, []x.Rectangle{{Width: 1, Height: 1}})
	id, err := x.NewCursorId(c.conn)
	if err != nil || x.CreateCursorChecked(c.conn, id, p, p, 0, 0, 0, 0, 0, 0, 0, 0).Check() != nil {
		return 0
	}
	return id
}

func (c *client) setCursor(shape ui.Cursor) {
	if shape != c.cursor {
		if shape == ui.Hidden && c.cursors[shape] == 0 {
			c.cursors[shape] = c.blankCursor()
		}
		c.cursor = shape
		x.ChangeWindowAttributes(c.conn, c.win, x.CwCursor, []uint32{uint32(c.cursors[shape])})
	}
}

func (c *client) push(e ui.Event) {
	events := c.frame.Events
	if n := len(events); n > 0 && e.Kind == ui.Motion && events[n-1].Kind == ui.Motion && (n >= 4096 || c.opts.WantSamples == nil || !c.opts.WantSamples()) {
		events[n-1] = e
		return
	}
	c.frame.Events = append(events, e)
}

func (c *client) motion(x, y int16) {
	c.push(ui.Event{Kind: ui.Motion, X: float32(x), Y: float32(y)})
}

func (c *client) pointerMods(state uint16) {
	c.push(ui.Event{Kind: ui.Modifiers, Shift: state&x.ModMaskShift != 0, Ctrl: state&x.ModMaskControl != 0, Alt: state&x.ModMask1 != 0, Super: state&x.ModMask4 != 0})
}

func (c *client) event(event xgb.Event) error {
	// Most root property traffic is unrelated to this window. In particular
	// desktop clocks and status bars must not defeat on-demand rendering.
	if e, ok := event.(x.PropertyNotifyEvent); ok && c.screen != nil && e.Window == c.screen.Root && e.Atom != x.AtomResourceManager {
		return nil
	}
	if e, ok := event.(shm.CompletionEvent); ok {
		if e.Shmseg == c.buffer.seg && e.Drawable == x.Drawable(c.win) {
			c.buffer.busy = false
		}
		return nil
	}
	f := &c.frame
	c.pacer.Wake()
	switch e := event.(type) {
	case x.MapNotifyEvent:
		if e.Window != c.win {
			return nil
		}
		c.mapped = true
		if c.opts.Suspend != nil {
			c.opts.Suspend(false)
		}
	case x.UnmapNotifyEvent:
		if e.Window != c.win {
			return nil
		}
		c.endDrag()
		c.mapped = false
		c.inhibitIdle(false)
		if c.opts.Suspend != nil {
			c.opts.Suspend(true)
		}
	case x.DestroyNotifyEvent:
		c.closed = true
	case x.ExposeEvent:
		c.exposed = c.exposed.Union(image.Rect(int(e.X), int(e.Y), int(e.X)+int(e.Width), int(e.Y)+int(e.Height)))
	case x.ConfigureNotifyEvent:
		c.origin = nil
		f.Width, f.Height = int(e.Width), int(e.Height)
	case x.FocusInEvent:
		f.State.Focused = true
	case x.FocusOutEvent:
		c.ime.close()
		f.State.Focused = false
		if s := &c.keys.xkb; s.compose != 0 {
			s.reset(s.compose)
		}
		c.cancelPaste()
		c.push(ui.Event{Kind: ui.Blur})
	case x.EnterNotifyEvent:
		c.motion(e.EventX, e.EventY)
	case x.LeaveNotifyEvent:
		// During the implicit button grab we still receive motion and release.
		if e.State&(x.ButtonMask1|x.ButtonMask2|x.ButtonMask3) == 0 {
			c.push(ui.Event{Kind: ui.Leave})
		}
	case x.MotionNotifyEvent:
		c.rootX, c.rootY = e.RootX, e.RootY
		c.positionDrag(e.RootX, e.RootY, e.Time)
		c.push(ui.Event{Kind: ui.Motion, X: float32(e.EventX), Y: float32(e.EventY), Shift: e.State&x.ModMaskShift != 0, Ctrl: e.State&x.ModMaskControl != 0, Alt: e.State&x.ModMask1 != 0, Super: e.State&x.ModMask4 != 0, WithMods: true})
	case x.ButtonPressEvent:
		c.rootX, c.rootY = e.RootX, e.RootY
		c.pointerMods(e.State)
		c.motion(e.EventX, e.EventY)
		switch e.Detail {
		case 1:
			c.pressTime = e.Time
			c.push(ui.Event{Kind: ui.Press, Time: uint32(e.Time)})
		case 2:
			c.push(ui.Event{Kind: ui.MiddlePress})
		case 3:
			c.push(ui.Event{Kind: ui.RightPress})
		case 4:
			c.push(ui.Event{Kind: ui.Scroll, Lines: -1})
		case 5:
			c.push(ui.Event{Kind: ui.Scroll, Lines: 1})
		case 6, 7:
			c.push(ui.Event{Kind: ui.Scroll, Horizontal: float32(e.Detail-6)*2 - 1})
		case 8:
			c.push(ui.Event{Kind: ui.BackPress})
		case 9:
			c.push(ui.Event{Kind: ui.ForwardPress})
		}
	case x.ButtonReleaseEvent:
		if e.Detail >= 1 && e.Detail <= 3 {
			c.pointerMods(e.State)
		}
		if e.Detail == 2 || e.Detail == 3 {
			c.motion(e.EventX, e.EventY)
			kind := ui.MiddleRelease
			if e.Detail == 3 {
				kind = ui.RightRelease
			}
			c.push(ui.Event{Kind: kind})
		}
		if e.Detail == 1 {
			if s := &c.source; s.data != nil && !s.released {
				c.positionDrag(e.RootX, e.RootY, e.Time)
				s.released, s.at, s.deadline = true, e.Time, time.Now().Add(selectionTimeout)
				c.advanceDrag()
			}
			c.pressTime = 0
			c.motion(e.EventX, e.EventY)
			c.push(ui.Event{Kind: ui.Release, Time: uint32(e.Time)})
		}
	case x.KeyPressEvent:
		c.keyTime = e.Time
		key := c.keys.key(e)
		if c.filterIME(key.Sym, e.Detail, e.State, e.Time, false) {
			return nil
		}
		if key.Sym == 0xff1b && c.source.data != nil && !c.source.released {
			c.endDrag()
			return nil
		}
		key.Code = uint32(e.Detail)
		switch key.Sym {
		case 0xffe1, 0xffe2:
			key.Shift = true
		case 0xffe3, 0xffe4:
			key.Ctrl = true
		case 0xffe9, 0xffea:
			key.Alt = true
		case 0xffeb, 0xffec:
			key.Super = true
		}
		// Core X11 auto-repeat is a release/press pair with the same timestamp.
		if n := len(f.Events); key.Repeat && n > 0 && f.Events[n-1].Kind == ui.KeyRelease && f.Events[n-1].Code == key.Code {
			f.Events = f.Events[:n-1]
		}
		c.push(key)
	case x.KeyReleaseEvent:
		if c.ime.conn != nil && c.keys.xkb.state != 0 {
			c.filterIME(c.keys.xkb.symbol(c.keys.xkb.state, uint32(e.Detail)), e.Detail, e.State, e.Time, true)
		}
		c.keys.released, c.keys.time = e.Detail, e.Time
		// X11's state describes the instant just before release.
		if c.keys.xkb.state != 0 {
			k := &c.keys.xkb
			switch k.symbol(k.state, uint32(e.Detail)) {
			case 0xffe1, 0xffe2:
				e.State &^= x.ModMaskShift
			case 0xffe3, 0xffe4:
				e.State &^= x.ModMaskControl
			case 0xffe9, 0xffea:
				e.State &^= x.ModMask1
			case 0xffeb, 0xffec:
				e.State &^= x.ModMask4
			}
			c.pointerMods(e.State)
		}
		c.push(ui.Event{Kind: ui.KeyRelease, Code: uint32(e.Detail)})
	case x.MappingNotifyEvent:
		if e.Request != x.MappingPointer {
			return c.keys.load(c.conn)
		}
	case x.PropertyNotifyEvent:
		if e.Atom == x.AtomResourceManager && e.Window == c.screen.Root {
			if scale := c.scale(); scale != f.CoordinateScale {
				c.applyScale(scale)
				if c.opts.ForceClient && !f.State.Fullscreen {
					f.BarHeight = c.opts.BarHeight
				}
				c.limits()
				c.exposed = image.Rect(0, 0, f.Width, f.Height)
				if p, err := x.QueryPointer(c.conn, c.win).Reply(); err == nil && p.SameScreen && p.WinX >= 0 && p.WinY >= 0 && int(p.WinX) < f.Width && int(p.WinY) < f.Height {
					c.motion(p.WinX, p.WinY)
				}
			}
		}
		if e.State == x.PropertyDelete && e.Window == c.outgoing.window && e.Atom == c.outgoing.property {
			c.sendChunk()
		}
		if e.State == x.PropertyNewValue && e.Window == c.win && e.Atom == c.atoms["GOI_PASTE"] && c.incoming != nil {
			c.readPaste()
		}
		if e.Window != c.win {
			break
		}
		if e.Atom == c.atoms["_NET_WM_STATE"] {
			states := c.atomList(c.win, e.Atom)
			f.State.Maximized = states[c.atom("_NET_WM_STATE_MAXIMIZED_VERT")] && states[c.atom("_NET_WM_STATE_MAXIMIZED_HORZ")]
			f.State.Fullscreen = states[c.atom("_NET_WM_STATE_FULLSCREEN")]
			if c.opts.ForceClient {
				f.BarHeight = c.opts.BarHeight
				if f.State.Fullscreen {
					f.BarHeight = 0
				}
				c.limits()
			}
		}
	case x.ClientMessageEvent:
		if e.Format != 32 || e.Window != c.win {
			break
		}
		if e.Type == c.atoms["WM_PROTOCOLS"] {
			switch e.Data.Data32[0] {
			case c.atom("WM_DELETE_WINDOW"):
				c.closed = c.opts.AllowClose == nil || c.opts.AllowClose()
			case c.atom("_NET_WM_PING"):
				// Return the original timestamp and client ID even while hidden.
				e.Window = c.screen.Root
				x.SendEvent(c.conn, false, c.screen.Root, x.EventMaskSubstructureNotify|x.EventMaskSubstructureRedirect, string(e.Bytes()))
			}
		} else if e.Type == c.atoms["XdndStatus"] || e.Type == c.atoms["XdndFinished"] {
			c.dragReply(e)
		} else if c.opts.FileDrops {
			c.drag(e)
		}
	case x.SelectionRequestEvent:
		c.serve(e)
	case x.SelectionNotifyEvent:
		c.receive(e)
	case x.SelectionClearEvent:
		if e.Selection == c.atoms["XdndSelection"] {
			c.source = dragSource{}
		} else if e.Selection == c.atoms["CLIPBOARD"] {
			c.clipboard = ""
		}
	}
	return nil
}
