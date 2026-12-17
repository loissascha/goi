//go:build !sdl3 && !gogpu

package goi

import (
	"image"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestWin32Renderer(t *testing.T) {
	if Backend != "goiwin32" {
		t.Fatal(Backend)
	}
	if err := Run(Options{Renderer: "vulkan"}, func(*UI) { t.Fatal("unexpected frame") }); err == nil {
		t.Fatal("accepted unsupported renderer")
	}
}

func TestWin32Controls(t *testing.T) {
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires an interactive desktop")
	}
	for _, bar := range []DecorationMode{DecorationsAuto, DecorationsClient} {
		n := 0
		err := Run(Options{Decorations: bar, Width: 500, Height: 300, Scale: 1.25}, func(u *UI) {
			n++
			w := u.Window()
			s := w.State()
			if s.ClientDecorated != (bar == DecorationsClient && !s.Fullscreen) {
				t.Errorf("bar: %+v", s)
			}
			switch n {
			case 1, 5:
				if s.Maximized || s.Fullscreen || u.Width != 400 || u.Height != 240 {
					t.Errorf("normal %v x %v: %+v", u.Width, u.Height, s)
				}
				if n == 1 {
					w.Maximize()
				} else {
					u.Close()
				}
			case 2, 4:
				if !s.Maximized || s.Fullscreen {
					t.Errorf("maximized: %+v", s)
				}
				if n == 2 {
					w.SetFullscreen(true)
				} else {
					w.Restore()
				}
			case 3:
				if !s.Fullscreen || s.Maximized {
					t.Errorf("fullscreen: %+v", s)
				}
				w.SetFullscreen(false)
			}
		})
		if err != nil || n != 5 {
			t.Fatalf("frame %d: %v", n, err)
		}
	}
}

func TestWin32WorkerWake(t *testing.T) {
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires an interactive desktop")
	}
	a := NewApp(AppOptions{})
	var closes int
	o := Options{FrameInterval: time.Hour, OnClose: func(*Renderer) { closes++ }}
	a.OpenWindow(o, func(u *UI) {
		u.Window().Minimize()
		go func() {
			a.CloseWindow()
			if !a.OpenWindow(o, func(u *UI) { u.Close(); a.Quit() }) {
				t.Error("could not reopen")
				a.Quit()
			}
		}()
	})
	timer := time.AfterFunc(5*time.Second, a.Quit)
	defer timer.Stop()
	if err := a.Run(); err != nil || closes != 2 {
		t.Fatalf("%d closes: %v", closes, err)
	}
}

func TestWin32FullscreenStartup(t *testing.T) {
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires an interactive desktop")
	}
	a := NewApp(AppOptions{QuitOnLastWindowClose: true})
	timer := time.AfterFunc(5*time.Second, a.Quit)
	defer timer.Stop()
	n := 0
	a.OpenWindow(Options{Width: 480, Height: 320, FixedSize: true, Fullscreen: true, Decorations: DecorationsClient}, func(u *UI) {
		n++
		w := u.Window()
		s := w.State()
		if n == 1 {
			if !s.Fullscreen || s.ClientDecorated || s.Resizable {
				t.Errorf("startup: %+v", s)
			}
			w.Restore()
		} else {
			if s.Fullscreen || !s.ClientDecorated || s.Resizable || u.Width != 480 || u.Height != 320 {
				t.Errorf("restored: %+v %v x %v", s, u.Width, u.Height)
			}
			u.Close()
		}
	})
	if err := a.Run(); err != nil || n != 2 {
		t.Fatalf("frames=%d: %v", n, err)
	}
}

func TestWin32TrayOnly(t *testing.T) {
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires an interactive desktop")
	}
	a := NewApp(AppOptions{Name: "Goi tray test"})
	closed := 0
	if err := a.SetTray(TrayOptions{Menu: []MenuItem{{Label: "Quit", Action: a.Quit}}}); err != nil {
		t.Fatal(err)
	}
	// Queue the same actions the tray worker forwards. The next action
	// runs after the window's native resources have been released.
	var open func()
	var thread uint32
	open = func() {
		if !a.OpenWindow(Options{OnClose: func(*Renderer) {
			closed++
			if closed == 2 {
				a.actions <- a.Quit
			} else {
				a.actions <- open
			}
		}}, func(u *UI) {
			tid := windows.GetCurrentThreadId()
			if thread != 0 && thread != tid {
				t.Error("App changed UI threads")
			}
			thread = tid
			u.Close()
		}) {
			t.Error("could not reopen")
			a.Quit()
		}
	}
	a.actions <- open
	err := a.Run()
	if err != nil || closed != 2 {
		t.Fatalf("%d closes: %v", closed, err)
	}
}

func TestWin32Run(t *testing.T) {
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires an interactive desktop")
	}
	user := windows.NewLazySystemDLL("user32.dll")
	send := user.NewProc("SendMessageW")
	getActive := user.NewProc("GetActiveWindow")
	closes := 0
	opts := Options{Width: 400, Height: 200, FrameInterval: 20 * time.Millisecond, OnClose: func(r *Renderer) {
		closes++
		if name, err := r.Name(); err != nil || name != "software" {
			t.Errorf("renderer %q: %v", name, err)
		}
	}}
	opts.Icon = image.NewRGBA(image.Rect(0, 0, 4, 8))
	if err := Run(opts, func(*UI) { t.Fatal("unexpected frame") }); err == nil {
		t.Fatal("accepted non-square icon")
	}
	opts.Icon = image.NewRGBA(image.Rect(0, 0, 32, 32))
	for pass := range 2 {
		frames := 0
		text := ""
		checked := false
		err := Run(opts, func(u *UI) {
			frames++
			h, _, _ := getActive.Call()
			if h == 0 || u.Window().State().Backend != Backend || u.Width != 400 || u.Height != 200 {
				t.Fatalf("window %x: %+v %v x %v", h, u.Window().State(), u.Width, u.Height)
			}
			u.TextField("edit", "", &text)
			u.Checkbox("check", "Check", &checked)
			switch frames {
			case 1:
				u.Window().SetTitle("Goi – 🪟")
				if icon, _, _ := send.Call(h, 0x7f, 1, 0); icon == 0 {
					t.Error("missing WM_GETICON")
				}
				click := func(y float32) {
					p := uintptr(40*u.scale) | uintptr(y*u.scale)<<16
					send.Call(h, 0x201, 1, p)
					send.Call(h, 0x202, 0, p)
				}
				click(35)
				for _, ch := range []uintptr{'a', 0xd83d, 0xde00} {
					send.Call(h, 0x102, ch, 1)
				}
				send.Call(h, 0x100, 37, 1)
				send.Call(h, 0x102, 'β', 2)
				click(80)
			case 2, 3:
				if text != "aββ😀" || !checked {
					t.Errorf("frame %d: %q, checked %v", frames, text, checked)
				}
				if frames == 3 {
					if pass == 0 {
						u.Close()
					} else {
						send.Call(h, 0x10, 0, 0)
					}
				}
			default:
				t.Fatal("close ignored")
			}
		})
		if err != nil || frames != 3 || closes != pass+1 {
			t.Fatalf("frames=%d closes=%d: %v", frames, closes, err)
		}
	}
}
