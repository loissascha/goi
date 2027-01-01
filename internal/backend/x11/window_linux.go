//go:build !android && !sdl3 && (goix11 || !goiwayland)

package x11

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
	ui "github.com/loissascha/goi/internal/backend/linuxui"
)

const maxDimension = 32767

// X11 window geometry and pointer events use pixels, even at fractional DPI.
// Prefer the desktop's Xft setting over unreliable physical monitor sizes.
func (c *client) scale() float32 {
	r, err := x.GetProperty(c.conn, false, c.screen.Root, x.AtomResourceManager, x.AtomString, 0, 65536).Reply()
	if err == nil {
		for line := range strings.SplitSeq(string(r.Value), "\n") {
			key, value, ok := strings.Cut(line, ":")
			if ok && strings.TrimSpace(key) == "Xft.dpi" {
				dpi, err := strconv.ParseFloat(strings.TrimSpace(value), 32)
				if err == nil && dpi >= 48 && dpi <= 768 {
					return float32(dpi / 96)
				}
			}
		}
	}
	return 1
}

func (c *client) applyScale(scale float32) {
	c.frame.CoordinateScale = scale
	o := &c.opts
	*o = c.logical
	for _, dim := range []*int{&o.Width, &o.Height, &o.MinWidth, &o.MinHeight, &o.MaxWidth, &o.MaxHeight, &o.BarHeight} {
		if *dim > 0 {
			*dim = max(1, int(float32(*dim)*scale+0.5))
		}
	}
}

func (c *client) open() error {
	f := &c.frame
	f.Backend = "goix11"
	c.logical = c.opts
	x.ChangeWindowAttributes(c.conn, c.screen.Root, x.CwEventMask, []uint32{x.EventMaskPropertyChange})
	c.applyScale(c.scale())
	o := &c.opts
	if o.AppID == "" {
		o.AppID = filepath.Base(os.Args[0])
	}
	if strings.ContainsRune(o.AppID+o.Title, 0) {
		return errors.New("invalid NUL in title or app ID")
	}
	f.Width, f.Height, f.Scale = o.Width, o.Height, 1
	if o.ForceClient {
		f.BarHeight = o.BarHeight
		f.Height += f.BarHeight
	}
	if f.Width < 1 || f.Height < 1 || f.Width > maxDimension || f.Height > maxDimension {
		return errors.New("invalid X11 window size")
	}
	if len(o.AppID) > 2*(c.buffer.maxWords-6)-1 {
		return errors.New("X11 app ID too long")
	}
	var err error
	if c.win, err = x.NewWindowId(c.conn); err != nil {
		return err
	}
	if c.gc, err = x.NewGcontextId(c.conn); err != nil {
		return err
	}
	mask := uint32(x.EventMaskExposure | x.EventMaskStructureNotify | x.EventMaskPropertyChange | x.EventMaskFocusChange |
		x.EventMaskKeyPress | x.EventMaskKeyRelease | x.EventMaskButtonPress | x.EventMaskButtonRelease | x.EventMaskPointerMotion | x.EventMaskEnterWindow | x.EventMaskLeaveWindow)
	if err = x.CreateWindowChecked(c.conn, c.screen.RootDepth, c.win, c.screen.Root, 0, 0, uint16(f.Width), uint16(f.Height), 0,
		x.WindowClassInputOutput, c.screen.RootVisual, x.CwEventMask, []uint32{mask}).Check(); err != nil {
		return err
	}
	x.CreateGC(c.conn, c.gc, x.Drawable(c.win), 0, nil)
	c.atoms = make(map[string]x.Atom)
	names := strings.Fields(`WM_PROTOCOLS WM_DELETE_WINDOW WM_CHANGE_STATE UTF8_STRING _NET_WM_NAME _NET_WM_PID _NET_WM_ICON _NET_WM_PING
		_NET_WM_STATE _NET_WM_STATE_FULLSCREEN _NET_WM_STATE_MAXIMIZED_VERT _NET_WM_STATE_MAXIMIZED_HORZ
		_NET_WM_MOVERESIZE _MOTIF_WM_HINTS CLIPBOARD TARGETS GOI_PASTE INCR text/plain;charset=utf-8 XdndAware XdndEnter XdndLeave XdndPosition
		XdndStatus XdndActionCopy XdndDrop XdndFinished XdndSelection XdndTypeList text/uri-list GOI_DROP`)
	requests := make([]x.InternAtomCookie, len(names))
	for i, n := range names {
		requests[i] = x.InternAtom(c.conn, false, uint16(len(n)), n)
	}
	for i, r := range requests {
		reply, err := r.Reply()
		if err != nil {
			return err
		}
		c.atoms[names[i]] = reply.Atom
	}
	a := c.atoms
	c.words(a["WM_PROTOCOLS"], x.AtomAtom, c.atom("WM_DELETE_WINDOW"), c.atom("_NET_WM_PING"))
	c.words(a["_NET_WM_PID"], x.AtomCardinal, uint32(os.Getpid()))
	c.text(x.AtomWmClass, x.AtomString, o.AppID+"\x00"+o.AppID+"\x00")
	if err := c.SetTitle(o.Title); err != nil {
		return err
	}
	if o.FileDrops {
		c.words(a["XdndAware"], x.AtomAtom, 5)
	}
	if o.ForceClient {
		c.words(a["_MOTIF_WM_HINTS"], a["_MOTIF_WM_HINTS"], 2, 0, 0, 0, 0)
	}
	c.limits()
	if o.Maximized {
		c.words(a["_NET_WM_STATE"], x.AtomAtom, c.atom("_NET_WM_STATE_MAXIMIZED_VERT"), c.atom("_NET_WM_STATE_MAXIMIZED_HORZ"))
	}
	if o.Fullscreen {
		c.words(a["_NET_WM_STATE"], x.AtomAtom, c.atom("_NET_WM_STATE_FULLSCREEN"))
	}
	if o.Icon != nil {
		c.icon(o.Icon)
	}
	if err := c.keys.load(c.conn); err != nil {
		return err
	}
	c.loadCursors()
	f.DesktopParent = fmt.Sprintf("x11:%x", c.win)
	f.Window = c
	f.SetCursor = c.setCursor
	f.ScreenOrigin = func() (int32, int32, bool) {
		if c.origin == nil {
			c.origin, _ = x.TranslateCoordinates(c.conn, c.win, c.screen.Root, 0, 0).Reply()
		}
		if c.origin == nil {
			return 0, 0, false
		}
		return int32(c.origin.DstX), int32(c.origin.DstY), true
	}
	f.TextInput = c.updateIME
	f.InhibitIdle = c.inhibitIdle
	f.Copy = c.copyText
	f.DragFiles = c.startDrag
	f.Paste = c.paste
	f.Damage = func(r image.Rectangle) { c.damage = r }
	return x.MapWindowChecked(c.conn, c.win).Check()
}

func (c *client) atom(name string) uint32 { return uint32(c.atoms[name]) }

func (c *client) text(prop, kind x.Atom, s string) {
	x.ChangeProperty(c.conn, x.PropModeReplace, c.win, prop, kind, 8, uint32(len(s)), []byte(s))
}

func (c *client) words(prop, kind x.Atom, values ...uint32) {
	data := make([]byte, len(values)*4)
	for i, v := range values {
		xgb.Put32(data[i*4:], v)
	}
	x.ChangeProperty(c.conn, x.PropModeReplace, c.win, prop, kind, 32, uint32(len(values)), data)
}

func (c *client) icon(src image.Image) {
	b := src.Bounds()
	if b.Empty() {
		return
	}
	// Fit the icon in one core protocol request.
	n := min(128, b.Dx(), b.Dy())
	for n*n+8 > c.buffer.maxWords {
		n /= 2
	}
	data := []uint32{uint32(n), uint32(n)}
	for y := range n {
		for x := range n {
			p := color.NRGBAModel.Convert(src.At(b.Min.X+x*b.Dx()/n, b.Min.Y+y*b.Dy()/n)).(color.NRGBA)
			data = append(data, uint32(p.A)<<24|uint32(p.R)<<16|uint32(p.G)<<8|uint32(p.B))
		}
	}
	c.words(c.atoms["_NET_WM_ICON"], x.AtomCardinal, data...)
}

func (c *client) limits() {
	o := c.opts
	bar := c.frame.BarHeight
	var hints [18]uint32
	hints[0] = 1 << 4 // PMinSize
	hints[5], hints[6] = uint32(max(o.MinWidth, 1)), uint32(max(o.MinHeight, 1)+bar)
	if o.MaxWidth > 0 || o.MaxHeight > 0 {
		hints[0] |= 1 << 5
		hints[7], hints[8] = maxDimension, maxDimension
		if o.MaxWidth > 0 {
			hints[7] = uint32(o.MaxWidth)
		}
		if o.MaxHeight > 0 {
			hints[8] = uint32(o.MaxHeight + bar)
		}
	}
	c.words(x.AtomWmNormalHints, x.AtomWmSizeHints, hints[:]...)
}

func (c *client) SetTitle(title string) error {
	if strings.ContainsRune(title, 0) || len(title) > 4*(c.buffer.maxWords-6) {
		return errors.New("invalid X11 title")
	}
	c.text(x.AtomWmName, x.AtomString, title)
	c.text(c.atoms["_NET_WM_NAME"], c.atoms["UTF8_STRING"], title)
	return nil
}

func (c *client) message(dest x.Window, kind string, data [5]uint32) {
	mask := uint32(0)
	win := dest
	if dest == c.screen.Root {
		mask = x.EventMaskSubstructureRedirect | x.EventMaskSubstructureNotify
		win = c.win
	}
	e := x.ClientMessageEvent{Window: win, Format: 32, Type: c.atoms[kind], Data: x.ClientMessageDataUnionData32New(data[:])}
	if dest != c.screen.Root && dest != c.win {
		// Drag sources can disappear while we are preparing a reply.
		x.SendEventChecked(c.conn, false, dest, mask, string(e.Bytes())).Check()
		return
	}
	x.SendEvent(c.conn, false, dest, mask, string(e.Bytes()))
}
func (c *client) Minimize() error {
	c.message(c.screen.Root, "WM_CHANGE_STATE", [5]uint32{3})
	return nil
}
func (c *client) maximize(action uint32) error {
	c.message(c.screen.Root, "_NET_WM_STATE", [5]uint32{action, c.atom("_NET_WM_STATE_MAXIMIZED_VERT"), c.atom("_NET_WM_STATE_MAXIMIZED_HORZ"), 1})
	return nil
}
func (c *client) Maximize() error { return c.maximize(1) }
func (c *client) Restore() error {
	if c.frame.State.Fullscreen {
		c.SetFullscreen(false)
	}
	x.MapWindow(c.conn, c.win)
	return c.maximize(0)
}
func (c *client) SetFullscreen(on bool) error {
	var action uint32
	if on {
		action = 1
	}
	c.message(c.screen.Root, "_NET_WM_STATE", [5]uint32{action, c.atom("_NET_WM_STATE_FULLSCREEN"), 0, 1})
	return nil
}
func (c *client) Move(serial uint32) { c.Resize(serial, 0) }
func (c *client) Resize(_ uint32, edge ui.Edge) {
	direction := map[ui.Edge]uint32{ui.Top | ui.Left: 0, ui.Top: 1, ui.Top | ui.Right: 2, ui.Right: 3,
		ui.Bottom | ui.Right: 4, ui.Bottom: 5, ui.Bottom | ui.Left: 6, ui.Left: 7, 0: 8}
	x.UngrabPointer(c.conn, x.TimeCurrentTime)
	c.message(c.screen.Root, "_NET_WM_MOVERESIZE", [5]uint32{uint32(c.rootX), uint32(c.rootY), direction[edge], 1, 1})
}
