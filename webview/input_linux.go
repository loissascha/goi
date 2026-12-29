//go:build !android && !sdl3

package webview

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unsafe"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/desktop"
	"golang.org/x/sys/unix"
)

// Public GTK3 gdkevents.h layouts. Allocate through GDK so private
// device metadata, event copies and window references work normally.
const (
	gdkMotion       = 3
	gdkPress        = 4
	gdkRelease      = 7
	gdkKeyPress     = 8
	gdkKeyRelease   = 9
	gdkFocus        = 12
	gdkScroll       = 31
	gdkScrollSmooth = 4
)

type eventHeader struct {
	kind   int32
	window uintptr
	send   int8
}
type timedEvent struct {
	kind   int32
	window uintptr
	send   int8
	time   uint32
}
type buttonEvent struct {
	timedEvent
	x, y          float64
	axes          uintptr
	state, button uint32
	device        uintptr
	rootX, rootY  float64
}
type scrollEvent struct {
	timedEvent
	x, y                 float64
	state, direction     uint32
	device               uintptr
	rootX, rootY, dx, dy float64
}
type keyEvent struct {
	timedEvent
	state, keyval uint32
	length        int32
	text          uintptr
	code          uint16
	group         uint8
}
type keymapKey struct {
	code         uint32
	group, level int32
}
type focusEvent struct {
	kind   int32
	window uintptr
	send   int8
	in     int16
}

func (b *webkit) newEvent(kind int32) unsafe.Pointer {
	e := gtk.eventNew(kind)
	h := (*eventHeader)(e)
	h.window = gtk.ref(gtk.window(b.view))
	h.send = 1
	seat := gtk.seat(gtk.display())
	if kind == gdkKeyPress || kind == gdkKeyRelease || kind == gdkFocus {
		gtk.device(e, gtk.keyboard(seat))
	} else {
		gtk.device(e, gtk.pointer(seat))
	}
	if kind != gdkFocus {
		(*timedEvent)(e).time = uint32(time.Now().UnixMilli())
	}
	return e
}

func (b *webkit) setFocus(on bool) {
	b.generation++
	e := b.newEvent(gdkFocus)
	if on {
		(*focusEvent)(e).in = 1
	}
	gtk.focus(b.view, e)
	gtk.eventFree(e)
}

func mods(m goi.Modifiers) uint32 {
	var state uint32
	if m.Shift() {
		state |= 1
	}
	if m&goi.ModCtrl != 0 {
		state |= 4
	}
	if m&goi.ModAlt != 0 {
		state |= 8
	}
	if m&goi.ModSuper != 0 {
		state |= 1 << 26
	}
	return state
}

func (b *webkit) mouse(kind int32, button uint32, x, y float64, state uint32) {
	if kind == gdkPress {
		b.generation++
	}
	e := b.newEvent(kind)
	m := (*buttonEvent)(e)
	m.x, m.y, m.rootX, m.rootY = x, y, x, y
	m.state, m.button = state, button
	gtk.event(b.view, e)
	gtk.eventFree(e)
}

func (b *webkit) input(u *goi.UI, p goi.Pointer) {
	focused := u.Focused(b.id) && u.Window().State().Focused
	if focused != b.focused {
		b.focused = focused
		post(func() { b.setFocus(focused) })
	}
	scale := float64(b.scale)
	over := p.Hovered || p.Held
	move := over != b.hovered || over && (p.X != b.x || p.Y != b.y)
	b.x, b.y, b.hovered = p.X, p.Y, over
	if move || p.Pressed|p.Released != 0 || p.Cancelled || p.WheelX != 0 || p.WheelY != 0 {
		post(func() {
			x, y := float64(p.X)*scale, float64(p.Y)*scale
			state := mods(p.Modifiers) | uint32(p.Buttons&^p.Pressed)<<8
			if move {
				b.mouse(gdkMotion, 0, x, y, state)
			}
			for i := range 3 {
				mask := goi.MouseButtons(1 << i)
				if p.Pressed&mask != 0 {
					b.mouse(gdkPress, uint32(i+1), x, y, state)
				}
				if p.Released&mask != 0 || p.Cancelled && i == 0 {
					b.mouse(gdkRelease, uint32(i+1), x, y, state|uint32(mask)<<8)
				}
			}
			if p.WheelX != 0 || p.WheelY != 0 {
				e := b.newEvent(gdkScroll)
				s := (*scrollEvent)(e)
				s.x, s.y = float64(p.WheelAt.X)*scale, float64(p.WheelAt.Y)*scale
				s.rootX, s.rootY, s.state, s.direction = s.x, s.y, state, gdkScrollSmooth
				s.dx, s.dy = float64(p.WheelX)/40, float64(p.WheelY)/40
				gtk.event(b.view, e)
				gtk.eventFree(e)
			}
		})
	}
	if focused {
		for _, k := range u.KeyEvents() {
			post(func() { b.key(k) })
		}
	}
}

var keysyms = map[rune]uint32{
	goi.KeyEnter: 0xff0d, goi.KeyEscape: 0xff1b, goi.KeyBackspace: 0xff08, goi.KeyTab: 0xff09,
	goi.KeyHome: 0xff50, goi.KeyLeft: 0xff51, goi.KeyUp: 0xff52, goi.KeyRight: 0xff53,
	goi.KeyDown: 0xff54, goi.KeyEnd: 0xff57, goi.KeyDelete: 0xffff, goi.KeySpace: 32,
}

func (b *webkit) key(k goi.KeyEvent) {
	if k.Down {
		b.generation++
	}
	if k.Modifiers == goi.ModCtrl && k.Key == 'A' {
		if k.Down {
			gtk.edit(b.view, "SelectAll")
		}
		return
	}
	if k.Modifiers == goi.ModCtrl && (k.Key == 'V' || k.Key == 'C' || k.Key == 'X') {
		if k.Down && !k.Repeat {
			b.clipboard(k.Key)
		}
		return
	}
	val := keysyms[k.Key]
	if k.Key > 0 {
		ch := k.Key
		if !k.Modifiers.Shift() {
			ch = unicode.ToLower(ch)
		}
		val = gtk.keyval(uint32(ch))
	}
	if val == 0 {
		return
	}
	kind := int32(gdkKeyRelease)
	if k.Down {
		kind = gdkKeyPress
	}
	e := b.newEvent(kind)
	key := (*keyEvent)(e)
	key.state, key.keyval = mods(k.Modifiers), val
	// GTK key bindings (including Backspace and arrow movement) also
	// translate the hardware code using the current GDK keymap.
	var entries *keymapKey
	var n int32
	if gtk.entries(gtk.keymap(gtk.display()), val, &entries, &n) != 0 {
		if n > 0 {
			key.code, key.group = uint16(entries.code), uint8(entries.group)
		}
		gtk.free((*byte)(unsafe.Pointer(entries)))
	}
	gtk.event(b.view, e)
	gtk.eventFree(e)
}

// An offscreen GDK connection has no Wayland input serial. Use the
// focused Goi window's clipboard service, never a page-visible bridge.
func (b *webkit) clipboard(key rune) {
	if key == 'V' {
		generation := b.generation
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			text, err := desktop.ReadText(ctx)
			if err != nil || text == "" {
				return
			}
			post(func() {
				if views[b.view] == b && generation == b.generation {
					gtk.insert(b.view, "InsertText", strings.ReplaceAll(text, "\x00", "\uFFFD"))
				}
			})
		}()
		return
	}
	const selection = `(()=>{const e=document.activeElement;
	if(e instanceof HTMLInputElement && e.type==="password")return;
	const text=e && typeof e.selectionStart==="number" ?
	  e.value.slice(e.selectionStart,e.selectionEnd) : String(getSelection());
	if(text && text.length <= 16777216)return text})()`
	var cut uintptr
	if key == 'X' {
		cut = uintptr(b.generation)
	}
	gtk.evalWorld(b.view, selection, -1, "goi.selection", 0, 0, signals.copy, cut)
}

func selectionReady(view, result, cut uintptr) {
	value := gtk.finish(view, result, 0)
	if value == 0 {
		return
	}
	defer gtk.unref(value)
	b := views[view]
	if b == nil || gtk.isString(value) == 0 {
		return
	}
	p := gtk.toString(value)
	text := unix.BytePtrToString(p)
	gtk.free(p)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if desktop.WriteText(ctx, text) == nil && cut != 0 {
			post(func() {
				if views[view] == b && uintptr(b.generation) == cut {
					gtk.edit(view, "Delete")
				}
			})
		}
	}()
}
