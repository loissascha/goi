//go:build !android && !sdl3 && (goiwayland || !goix11)

package wayland

import (
	"errors"
	"fmt"
	"image"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/loissascha/goi/internal/layercfg"
	"golang.org/x/sys/unix"
)

func TestMissingLayerProtocol(t *testing.T) {
	path := filepath.Join(t.TempDir(), "display")
	t.Setenv("WAYLAND_DISPLAY", path)
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	done := make(chan error, 1)
	go func() {
		c, err := l.AcceptUnix()
		if err != nil {
			done <- err
			return
		}
		defer c.Close()
		f, err := c.File()
		if err != nil {
			done <- err
			return
		}
		defer f.Close()
		w := wire{fd: int(f.Fd())}
		for _, op := range []uint32{1, 0, 0} {
			id, got, m, e := w.receive()
			if e == unix.EAGAIN {
				if err = w.wait(time.Now().Add(time.Second)); err != nil {
					done <- err
					return
				}
				id, got, m, e = w.receive()
			}
			if e != nil || id != 1 || op != got {
				done <- fmt.Errorf("display request %v %v %v", id, got, e)
				return
			}
			if op == 0 {
				w.send(m.word(0), 0, 1)
			}
		}
		done <- w.err
	}()
	_, err = OpenLayers()
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if !errors.Is(err, layercfg.Protocol) || !errors.Is(err, layercfg.Unsupported) {
		t.Fatal(err)
	}
}

func TestLayerInputAndRemoval(t *testing.T) {
	c, _ := pair(t)
	c.keyboard, c.seat, c.capabilities = 6, 7, hasPointer|hasKeyboard
	d := &Layers{client: c}
	a := &View{client: &client{surface: 11}, outputID: 30}
	b := &View{client: &client{surface: 12}, outputID: 31}
	d.views = []*View{a, b}
	send := func(id, op uint32, args ...uint32) {
		if err := d.route(id, op, words(args...)); err != nil {
			t.Fatal(err)
		}
	}
	send(5, 0, 22, 11, 256, 512)
	send(5, 3, 23, 9, 0x110, 1)
	send(6, 1, 24, 12, 0)
	if !b.frame.State.Focused || a.serial != 23 || len(a.frame.Events) != 2 || len(b.frame.Events) != 0 {
		t.Fatal("crossed input")
	}
	send(7, 0, 0)
	if a.frame.Events[2].Kind != Leave || b.frame.Events[0].Kind != Blur || b.frame.State.Focused || a.serial != 0 {
		t.Fatal("lost seat")
	}
	c.outputs = map[uint32]*output{30: {scale: 2}}
	a.compositorVersion = 4
	send(11, 0, 30)
	d.syncOutputs()
	if a.closed || !b.closed || a.pendingScale != 2 {
		t.Fatal("output lifetime")
	}
}

func TestLayerConfigureAndUpdate(t *testing.T) {
	c, s := pair(t)
	c.discovery = &discovery{version: 1}
	c.surface = 9
	d := &Layers{client: c}
	cfg := layercfg.Config{Anchor: 13, Height: 36, Keyboard: 2}
	v := &View{client: c, owner: d, config: cfg}
	if err := v.Update(cfg); !errors.Is(err, layercfg.Feature) {
		t.Fatal(err)
	}
	if err := v.configure(0, words(4)); err == nil {
		t.Fatal("short configure")
	}
	if err := v.configure(0, words(78, 1920, 0)); err != nil || c.frame.Height != 36 || c.frame.Width != 1920 || !c.configured {
		t.Fatal(err)
	}
	id, op, m, err := s.receive()
	if err != nil || id != c.shell || op != 6 || m.word(0) != 78 {
		t.Fatal(id, op, m, err)
	}
	c.discovery.version = 4
	cfg.Layer = 2
	cfg.InputRegion = []image.Rectangle{}
	if err := v.Update(cfg); err != nil {
		t.Fatal(err)
	}
	for _, want := range []uint32{8, 0, 1, 2, 3, 4, 1, 5, 0, 6} {
		_, op, m, err = s.receive()
		if op != want || err != nil || op == 5 && m.word(0) == 0 {
			t.Fatal(op, want, err)
		}
	}
	if _, _, _, err = s.receive(); err != unix.EAGAIN {
		t.Fatal(err)
	}
	if err = v.configure(1, nil); err != nil || !v.closed {
		t.Fatal(err)
	}
}

func TestGrabbedPopupRouting(t *testing.T) {
	c, _ := pair(t)
	d := &Layers{client: c}
	parent := &View{client: &client{surface: 11}}
	child := &View{client: &client{surface: 12}, parent: parent, grab: true}
	menu := &View{client: &client{surface: 13}, parent: child, grab: true}
	d.views = []*View{parent, child, menu}
	var called bool
	menu.OnKey = func(k string) bool { called = k == "Escape"; return called }
	c.frame.Events = []Event{{Kind: Key, Sym: 0xff1b}, {Kind: Motion}, {Kind: Key, Rune: 'x'}}
	if err := d.deliver(parent); err != nil {
		t.Fatal(err)
	}
	if !called || len(parent.frame.Events) != 1 || parent.frame.Events[0].Kind != Motion || len(child.frame.Events) != 0 || len(menu.frame.Events) != 1 || menu.frame.Events[0].Rune != 'x' {
		t.Fatal("incorrect grab routing")
	}
}

func TestLayerRepeatStopsOnBlur(t *testing.T) {
	c, _ := pair(t)
	c.discovery = &discovery{}
	c.repeat.client = c
	c.repeat.configure(25, 300)
	c.repeat.start(116, Event{Sym: 0xff54}, time.Now(), true)
	if c.repeat.next.IsZero() {
		t.Fatal("no Down repeat")
	}
	c.keyboardLost()
	if !c.repeat.next.IsZero() {
		t.Fatal("repeat after blur")
	}
}

func BenchmarkLayerIdle(b *testing.B) {
	for _, n := range []int{1, 3, 6, 12} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			views := make([]View, n)
			for i := range views {
				v := &views[i]
				v.client = &client{configured: true, geometry: Options{OnDemand: true}}
				v.pacer.Presented(false)
				v.pacer.Presented(false)
			}
			for b.Loop() {
				for i := range views {
					at, err := views[i].step(time.Now())
					if err != nil || !at.IsZero() {
						b.Fatal(at, err)
					}
				}
			}
		})
	}
}
