//go:build !android && !sdl3 && !gogpu && (goix11 || !goiwayland)

package x11

import (
	"os"

	"github.com/ebitengine/purego"
	x "github.com/jezek/xgb/xproto"
)

// XKB resolves layout groups, levels, locks and keypad keys that cannot be
// reconstructed from core keysyms alone. Use a short-lived XCB connection
// only to fetch the server's keymap; XGB owns all window events.
type xkbState struct {
	lib, state, compose           uintptr
	update                        func(uintptr, uint32, uint32, uint32, uint32, uint32, uint32) uint32
	symbol                        func(uintptr, uint32) uint32
	freeState, freeCompose, reset func(uintptr)
	feed                          func(uintptr, uint32) int32
	status                        func(uintptr) int32
	composed                      func(uintptr) uint32
}

func (s *xkbState) close() {
	if s.compose != 0 {
		s.freeCompose(s.compose)
	}
	if s.state != 0 {
		s.freeState(s.state)
	}
	if s.lib != 0 {
		purego.Dlclose(s.lib)
	}
	*s = xkbState{}
}

func (s *xkbState) load() {
	s.close()
	lib, err := purego.Dlopen("libxkbcommon-x11.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return
	}
	s.lib = lib
	defer func() {
		if s.state == 0 {
			s.close()
		}
	}()
	var connect func(string, uintptr) uintptr
	var disconnect func(uintptr)
	var setup func(uintptr, uint16, uint16, uint32, uintptr, uintptr, uintptr, uintptr) int32
	var device func(uintptr) int32
	var context func(uint32) uintptr
	var freeContext, freeMap func(uintptr)
	var keymap func(uintptr, uintptr, int32, uint32) uintptr
	var state func(uintptr) uintptr
	purego.RegisterLibFunc(&connect, lib, "xcb_connect")
	purego.RegisterLibFunc(&disconnect, lib, "xcb_disconnect")
	purego.RegisterLibFunc(&setup, lib, "xkb_x11_setup_xkb_extension")
	purego.RegisterLibFunc(&device, lib, "xkb_x11_get_core_keyboard_device_id")
	purego.RegisterLibFunc(&context, lib, "xkb_context_new")
	purego.RegisterLibFunc(&freeContext, lib, "xkb_context_unref")
	purego.RegisterLibFunc(&keymap, lib, "xkb_x11_keymap_new_from_device")
	purego.RegisterLibFunc(&freeMap, lib, "xkb_keymap_unref")
	purego.RegisterLibFunc(&state, lib, "xkb_state_new")
	purego.RegisterLibFunc(&s.freeState, lib, "xkb_state_unref")
	purego.RegisterLibFunc(&s.update, lib, "xkb_state_update_mask")
	purego.RegisterLibFunc(&s.symbol, lib, "xkb_state_key_get_one_sym")
	conn := connect(os.Getenv("DISPLAY"), 0)
	if conn == 0 {
		return
	}
	defer disconnect(conn)
	if setup(conn, 1, 0, 0, 0, 0, 0, 0) == 0 {
		return
	}
	id := device(conn)
	if id < 0 {
		return
	}
	ctx := context(0)
	if ctx == 0 {
		return
	}
	defer freeContext(ctx)
	m := keymap(ctx, conn, id, 0)
	if m == 0 {
		return
	}
	defer freeMap(m)
	s.state = state(m)
	if s.state != 0 {
		s.initCompose(ctx)
	}
}

func (s *xkbState) initCompose(ctx uintptr) {
	locale := "C"
	for _, name := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := os.Getenv(name); v != "" {
			locale = v
			break
		}
	}
	var table func(uintptr, string, uint32) uintptr
	var unref func(uintptr)
	var create func(uintptr, uint32) uintptr
	purego.RegisterLibFunc(&table, s.lib, "xkb_compose_table_new_from_locale")
	purego.RegisterLibFunc(&unref, s.lib, "xkb_compose_table_unref")
	purego.RegisterLibFunc(&create, s.lib, "xkb_compose_state_new")
	purego.RegisterLibFunc(&s.freeCompose, s.lib, "xkb_compose_state_unref")
	purego.RegisterLibFunc(&s.reset, s.lib, "xkb_compose_state_reset")
	purego.RegisterLibFunc(&s.feed, s.lib, "xkb_compose_state_feed")
	purego.RegisterLibFunc(&s.status, s.lib, "xkb_compose_state_get_status")
	purego.RegisterLibFunc(&s.composed, s.lib, "xkb_compose_state_get_one_sym")
	t := table(ctx, locale, 0)
	if t == 0 {
		return
	}
	defer unref(t)
	s.compose = create(t, 0)
}

func (s *xkbState) lookup(key x.KeyPressEvent) uint32 {
	mods := uint32(key.State & 255)
	locks := mods & x.ModMaskLock
	s.update(s.state, mods&^locks, 0, locks, 0, 0, uint32(key.State>>13&3))
	sym := s.symbol(s.state, uint32(key.Detail))
	if s.compose == 0 {
		return sym
	}
	if key.State&x.ModMaskControl != 0 || sym == 0xff1b {
		s.reset(s.compose)
		return sym
	}
	s.feed(s.compose, sym)
	switch s.status(s.compose) {
	case 1: // composing
		return 0
	case 2: // composed
		sym = s.composed(s.compose)
		s.reset(s.compose)
	case 3: // cancelled
		s.reset(s.compose)
	}
	return sym
}
