//go:build !android && !sdl3 && !gogpu && (goix11 || !goiwayland)

package x11

import (
	"image"
	"testing"

	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
	ui "github.com/loissascha/goi/internal/backend/linuxui"
)

func TestTabletState(t *testing.T) {
	reply := make([]byte, 32)
	xgb.Put16(reply[8:], 2)
	for _, use := range []uint16{3, 1} {
		b := make([]byte, 20+44)
		xgb.Put16(b, 9)
		xgb.Put16(b[2:], use)
		xgb.Put16(b[6:], 1)
		xgb.Put16(b[8:], 6)
		b[10] = 1
		copy(b[12:], "Stylus")
		class := b[20:]
		xgb.Put16(class, 2)
		xgb.Put16(class[2:], 11)
		xgb.Put16(class[4:], 9)
		xgb.Put32(class[8:], 77)
		xgb.Put32(class[20:], 2048)
		xgb.Put32(class[28:], 512)
		reply = append(reply, b...)
	}
	p, ok := tabletState(reply, 77)
	if !ok || !p.HasPressure || p.ID != 9 || p.Pressure != .25 {
		t.Fatal(p)
	}
	for n := 0; n < len(reply); n++ {
		if p, _ := tabletState(reply[:n], 77); p.HasPressure {
			t.Fatalf("truncated at %d", n)
		}
	}
	xgb.Put16(reply[len(reply)-40:], 7)
	if p, available := tabletState(reply, 77); !available || p.InRange {
		t.Fatal("mouse reported pen state")
	}
}

func TestX11CloseVetoAndTabletProbe(t *testing.T) {
	xvfb(t, true)
	frames, requests := 0, 0
	pixels := image.NewRGBA(image.Rect(0, 0, 200, 140))
	err := Run(ui.Options{Width: 200, Height: 140, AllowClose: func() bool { requests++; return requests == 2 }}, func(f ui.Frame) (*image.RGBA, bool, error) {
		c := f.Window.(*client)
		frames++
		if frames == 1 {
			var tablet tablet
			tablet.init(c.conn)
			if tablet.opcode == 0 || len(tablet.query(c.conn, 48, 0)) < 32 {
				t.Fatal("XI2 probe failed")
			}
		}
		if frames > 20 {
			t.Fatal("WM_DELETE_WINDOW ignored")
		}
		if frames == 1 || requests == 1 {
			e := x.ClientMessageEvent{Format: 32, Window: c.win, Type: c.atoms["WM_PROTOCOLS"], Data: x.ClientMessageDataUnionData32New([]uint32{c.atom("WM_DELETE_WINDOW"), 0, 0, 0, 0})}
			x.SendEvent(c.conn, false, c.win, 0, string(e.Bytes()))
		}
		return pixels, false, nil
	})
	if err != nil || frames < 2 || requests != 2 {
		t.Fatalf("frames=%d requests=%d error=%v", frames, requests, err)
	}
}
