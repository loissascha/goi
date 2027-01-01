//go:build !android && !sdl3 && (goix11 || !goiwayland)

package x11

import (
	"context"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/godbus/dbus/v5"
	x "github.com/jezek/xgb/xproto"
	ui "github.com/loissascha/goi/internal/backend/linuxui"
)

// Opt in to the Fcitx5 input context on the session bus. Keep the existing
// XKB path when unavailable. Never forward a password or surrounding text.
const contextInterface = "org.fcitx.Fcitx.InputContext1"

type fcitx struct {
	target  string
	conn    *dbus.Conn
	obj     dbus.BusObject
	signals chan *dbus.Signal
	caret   [4]int
}

func (i *fcitx) close() {
	if i.conn != nil {
		i.conn.Close()
	}
	*i = fcitx{}
}

func (c *client) updateIME(target string, password, multiline bool, caret [4]int) {
	i := &c.ime
	if password || !c.frame.State.Focused {
		target = ""
	}
	if i.target != target {
		i.close()
		i.target = target
		if target == "" || os.Getenv("GOI_X11_IME") != "fcitx5" {
			return
		}
		conn, err := dbus.ConnectSessionBus()
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		defer cancel()
		manager := conn.Object("org.fcitx.Fcitx5", "/org/freedesktop/portal/inputmethod")
		var path dbus.ObjectPath
		var token []byte
		opts := []struct{ Key, Value string }{{"program", c.opts.AppID}, {"display", "x11:" + os.Getenv("DISPLAY")}}
		call := manager.CallWithContext(ctx, "org.fcitx.Fcitx.InputMethod1.CreateInputContext", dbus.FlagNoAutoStart, opts)
		if call.Store(&path, &token) != nil || !path.IsValid() {
			conn.Close()
			return
		}
		i.conn = conn
		i.obj = conn.Object("org.fcitx.Fcitx5", path)
		i.signals = make(chan *dbus.Signal, 64)
		conn.Signal(i.signals)
		if conn.AddMatchSignalContext(ctx, dbus.WithMatchSender("org.fcitx.Fcitx5"), dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(contextInterface)) != nil {
			i.close()
			i.target = target
			return
		}
		i.obj.Call(contextInterface+".SetCapability", dbus.FlagNoReplyExpected, uint64(2|16))
		i.obj.Call(contextInterface+".FocusIn", dbus.FlagNoReplyExpected)
	}
	if i.conn == nil || i.caret == caret {
		return
	}
	i.caret = caret
	pos, err := x.TranslateCoordinates(c.conn, c.win, c.screen.Root, int16(caret[0]), int16(caret[1])).Reply()
	if err == nil && pos != nil {
		i.obj.Call(contextInterface+".SetCursorRect", dbus.FlagNoReplyExpected, int32(pos.DstX), int32(pos.DstY), int32(caret[2]), int32(caret[3]))
	}
}

func (c *client) filterIME(sym uint32, code x.Keycode, state uint16, stamp x.Timestamp, release bool) bool {
	i := &c.ime
	if i.conn == nil || sym == 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	var handled bool
	if err := i.obj.CallWithContext(ctx, contextInterface+".ProcessKeyEvent", dbus.FlagNoAutoStart, sym, uint32(code), uint32(state), release, uint32(stamp)).Store(&handled); err != nil {
		target := i.target
		i.close()
		i.target = target
		c.push(ui.Event{Kind: ui.Preedit, Target: target})
		return false
	}
	return handled
}

func (c *client) imeSignal(s *dbus.Signal) {
	if c.ime.obj == nil || s.Path != c.ime.obj.Path() || len(s.Body) == 0 {
		return
	}
	e := ui.Event{Target: c.ime.target}
	switch s.Name {
	case contextInterface + ".CommitString":
		if dbus.Store(s.Body, &e.Text) != nil {
			return
		}
		e.Kind = ui.Commit
	case contextInterface + ".UpdateFormattedPreedit":
		var parts []struct {
			Text   string
			Format int32
		}
		var cursor int32
		if dbus.Store(s.Body, &parts, &cursor) != nil {
			return
		}
		var buf strings.Builder
		for _, p := range parts {
			buf.WriteString(p.Text)
		}
		e.Kind, e.Text = ui.Preedit, buf.String()
		e.Start = utf8.RuneCountInString(e.Text[:min(len(e.Text), max(0, int(cursor)))])
	default:
		return
	}
	c.push(e)
}
