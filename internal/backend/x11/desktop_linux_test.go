//go:build !android && !sdl3 && !gogpu && (goix11 || !goiwayland)

package x11

import (
	"fmt"
	"image"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
	ui "github.com/loissascha/goi/internal/backend/linuxui"
)

func TestXKBLayouts(t *testing.T) {
	if _, err := exec.LookPath("setxkbmap"); err != nil {
		t.Skip("requires setxkbmap")
	}
	xvfb(t, true)
	t.Setenv("LC_ALL", "C.UTF-8")
	layout := func(name string) {
		if out, err := exec.Command("setxkbmap", "-layout", name).CombinedOutput(); err != nil {
			t.Fatalf("setxkbmap: %v: %s", err, out)
		}
	}
	layout("de")
	stage := 0
	err := Run(ui.Options{Width: 200, Height: 100}, func(f ui.Frame) (*image.RGBA, bool, error) {
		c := f.Window.(*client)
		if c.keys.xkb.state == 0 {
			t.Skip("requires libxkbcommon-x11")
		}
		press := func(code x.Keycode, mods uint16) {
			e := x.KeyPressEvent{Event: c.win, Detail: code, State: mods}
			x.SendEvent(c.conn, false, c.win, x.EventMaskKeyPress, string(e.Bytes()))
		}
		if stage == 0 {
			press(29, 0)          // German Z
			press(24, x.ModMask5) // AltGr+Q
			press(21, 0)          // dead acute
			press(26, 0)          // E
			stage++
		}
		for _, e := range f.Events {
			if e.Kind != ui.Key || e.Rune == 0 {
				continue
			}
			want := []rune{'z', '@', 'é', 'Y'}
			if stage > len(want) || e.Rune != want[stage-1] {
				t.Fatalf("step %d: unexpected key %+v", stage, e)
			}
			stage++
			if stage == 4 {
				layout("us")
				press(29, x.ModMaskShift)
			}
			if stage == 5 {
				return nil, true, nil
			}
		}
		return image.NewRGBA(image.Rect(0, 0, f.Width, f.Height)), false, nil
	})
	if err != nil || stage != 5 {
		t.Fatalf("stage %d: %v", stage, err)
	}
}

func TestIceWM(t *testing.T) {
	if _, err := exec.LookPath("icewm"); err != nil {
		t.Skip("requires IceWM")
	}
	xvfb(t, true)
	// Observe the WM registration on our private root before mapping Goi.
	conn, err := xgb.NewConn()
	if err != nil {
		t.Fatal(err)
	}
	root := x.Setup(conn).DefaultScreen(conn).Root
	name := "_NET_SUPPORTING_WM_CHECK"
	atom, err := x.InternAtom(conn, false, uint16(len(name)), name).Reply()
	if err != nil {
		t.Fatal(err)
	}
	if err := x.ChangeWindowAttributesChecked(conn, root, x.CwEventMask, []uint32{x.EventMaskPropertyChange}).Check(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	wm := exec.CommandContext(t.Context(), "icewm")
	wm.Env = append(os.Environ(), "HOME="+dir, "ICEWM_PRIVCFG="+dir, "SESSION_MANAGER=", "DBUS_SESSION_BUS_ADDRESS=")
	if err := wm.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { wm.Process.Kill(); wm.Wait() })
	for {
		e, err := conn.WaitForEvent()
		if err != nil || e == nil {
			t.Fatalf("waiting for IceWM: %v", err)
		}
		if p, ok := e.(x.PropertyNotifyEvent); ok && p.Atom == atom.Atom {
			break
		}
	}
	conn.Close()
	// Close signals shutdown asynchronously. Drain the observer before
	// the next connection registers XGB extension event decoders.
	for {
		if e, err := conn.WaitForEvent(); e == nil && err == nil {
			break
		}
	}
	for _, clientBar := range []bool{false, true} {
		t.Run(fmt.Sprintf("client=%t", clientBar), func(t *testing.T) {
			o := ui.Options{Width: 430, Height: 260, ForceClient: clientBar, BarHeight: 32, FrameInterval: 5 * time.Millisecond}
			stage := 0
			start := time.Now()
			err := Run(o, func(f ui.Frame) (*image.RGBA, bool, error) {
				if time.Since(start) > 3*time.Second {
					t.Fatalf("stuck at stage %d: %+v %dx%d bar=%d", stage, f.State, f.Width, f.Height, f.BarHeight)
				}
				normal := !f.State.Fullscreen && !f.State.Maximized && f.Width == 430 && f.Height-f.BarHeight == 260
				switch stage {
				case 0:
					if normal && f.State.Focused {
						f.Window.Maximize()
						stage++
					}
				case 1:
					if f.State.Maximized && f.Width > 430 {
						f.Window.Restore()
						stage++
					}
				case 2:
					if normal {
						f.Window.SetFullscreen(true)
						stage++
					}
				case 3:
					if f.State.Fullscreen && f.Width == 1024 && f.Height == 768 && f.BarHeight == 0 {
						f.Window.SetFullscreen(false)
						stage++
					}
				case 4:
					if normal && (f.BarHeight > 0) == clientBar {
						return nil, true, nil
					}
				}
				return image.NewRGBA(image.Rect(0, 0, f.Width, f.Height)), false, nil
			})
			if err != nil || stage != 4 {
				t.Fatalf("stage %d: %v", stage, err)
			}
		})
	}
}
