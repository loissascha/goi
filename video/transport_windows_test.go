//go:build amd64 && !gogpu && !sdl3

package video

import (
	"os"
	"testing"
	"time"
	"unsafe"

	"github.com/loissascha/goi/internal/backend"
)

func TestAppCommands(t *testing.T) {
	p := newPlayer("test", nil)
	l := layer{player: p}
	l.transportSession.init(0)
	if l.AppCommand(10) {
		t.Fatal("intercepted volume")
	}
	for _, code := range []uint16{46, 49, 49, 50, 14} {
		if !l.AppCommand(code) {
			t.Fatal(code)
		}
	}
	l.DispatchMedia()
	if p.play || p.seek != 10*time.Second {
		t.Fatal(p.play, p.seek)
	}
	l.AppCommand(46)
	l.AppCommand(13)
	l.DispatchMedia()
	if p.play || p.seek != 0 {
		t.Fatal(p.play, p.seek)
	}
}

func TestSystemTransport(t *testing.T) {
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires a logged-in Windows desktop")
	}
	w := testWindow(t)
	for range 3 {
		l := &layer{player: newPlayer("test", nil)}
		l.transportSession.init(w.Handle())
		w.ShowVideo(l)
		state := backend.VideoState{Ready: true, Playing: true, Duration: 30 * time.Second, Position: 6 * time.Second}
		l.publish(state, 1)
		if err := l.transportSession.err; err != nil {
			t.Fatal(err)
		}
		if !l.button.active || !l.position.active || l.timeline == nil {
			t.Fatal("incomplete SMTC registration")
		}
		var status uint32
		var ticks int64
		l.controls.call(6, uintptr(unsafe.Pointer(&status)))
		l.timeline.call(14, uintptr(unsafe.Pointer(&ticks)))
		if status != 3 || ticks != 60000000 {
			t.Fatal(status, ticks)
		}
		for _, cmd := range []uintptr{46, 49, 47} {
			result, _, _ := user32.NewProc("SendMessageW").Call(w.Handle(), 0x319, 0, cmd<<16)
			if result != 1 {
				t.Fatalf("unhandled command %d", cmd)
			}
		}
		l.DispatchMedia()
		if l.player.play || l.player.seek != 10*time.Second {
			t.Fatal(l.player.play, l.player.seek)
		}
		w.CloseVideo()
		if l.button.active || l.position.active || l.controls != nil {
			t.Fatal("session retained")
		}
	}
}
