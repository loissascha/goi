//go:build !android && !sdl3 && (goix11 || !goiwayland)

package x11

import (
	"bufio"
	"context"
	"fmt"
	"image"
	"image/color"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/shm"
	x "github.com/jezek/xgb/xproto"
	ui "github.com/loissascha/goi/internal/backend/linuxui"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/gles"
)

// Use a private server: the test deliberately takes clipboard ownership.
func xvfb(t *testing.T, shared bool) {
	t.Helper()
	if _, err := exec.LookPath("Xvfb"); err != nil {
		t.Skip("requires Xvfb")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	args := []string{"-displayfd", "1", "-screen", "0", "1024x768x24", "-nolisten", "tcp", "-noreset"}
	if !shared {
		args = append(args, "-extension", "MIT-SHM")
	}
	cmd := exec.CommandContext(ctx, "Xvfb", args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); cmd.Wait() })
	number, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DISPLAY", ":"+strings.TrimSpace(number))
	t.Setenv("XAUTHORITY", os.DevNull)
}

func TestX11Presentation(t *testing.T) {
	for _, shared := range []bool{false, true} {
		t.Run(fmt.Sprintf("shared=%t", shared), func(t *testing.T) {
			xvfb(t, shared)
			pixels := image.NewRGBA(image.Rect(0, 0, 500, 300))
			pixels.SetRGBA(3, 299, color.RGBA{11, 22, 33, 255})
			stage := 0
			var pasted, pressed, released bool
			err := Run(ui.Options{Width: 500, Height: 300, FrameInterval: time.Millisecond}, func(f ui.Frame) (*image.RGBA, bool, error) {
				c := f.Window.(*client)
				for _, e := range f.Events {
					switch e.Kind {
					case ui.Paste:
						pasted = e.Target == "editor" && e.Text == "αβ🚀"
					case ui.Press:
						pressed = true
					case ui.Release:
						released = pressed
					}
				}
				switch stage {
				case 0:
					if !f.Copy("αβ🚀") {
						t.Fatal("failed to own clipboard")
					}
					f.Paste("editor")
					press := x.ButtonPressEvent{Event: c.win, Detail: 1, EventX: 10, EventY: 20}
					x.SendEvent(c.conn, false, c.win, x.EventMaskButtonPress, string(press.Bytes()))
					x.SendEvent(c.conn, false, c.win, x.EventMaskButtonRelease, string(x.ButtonReleaseEvent(press).Bytes()))
					stage++
				case 1:
					// The initial Expose may arrive after MapNotify. Wait for
					// the subsequent input round trip before testing damage.
					if !pasted || !released || !c.exposed.Empty() {
						break
					}
					if (c.buffer.seg != 0) != shared {
						t.Fatalf("unexpected SHM segment %d", c.buffer.seg)
					}
					r, err := x.GetImage(c.conn, x.ImageFormatZPixmap, x.Drawable(c.win), 3, 299, 1, 1, 0xffffffff).Reply()
					if err != nil || xgb.Get32(r.Data)&0xffffff != 0x0b1621 {
						t.Fatalf("initial upload: %v, %v", r, err)
					}
					pixels.SetRGBA(3, 299, color.RGBA{1, 2, 3, 255})
					pixels.SetRGBA(4, 299, color.RGBA{99, 99, 99, 255})
					f.Damage(image.Rect(3, 299, 4, 300))
					stage++
				case 2:
					r, err := x.GetImage(c.conn, x.ImageFormatZPixmap, x.Drawable(c.win), 3, 299, 2, 1, 0xffffffff).Reply()
					if err != nil {
						t.Fatal(err)
					}
					if xgb.Get32(r.Data)&0xffffff != 0x010203 || xgb.Get32(r.Data[4:])&0xffffff != 0 {
						t.Fatalf("partial upload %v", r.Data)
					}
					x.ConfigureWindow(c.conn, c.win, x.ConfigWindowWidth, []uint32{510})
					stage++
					f.Damage(image.Rectangle{})
				case 3:
					if f.Width == 510 {
						pixels = image.NewRGBA(image.Rect(0, 0, 510, 300))
						c.message(c.win, "WM_PROTOCOLS", [5]uint32{c.atom("WM_DELETE_WINDOW")})
						stage++
					}
				}
				return pixels, false, nil
			})
			if err != nil || stage != 4 {
				t.Fatalf("stage %d pasted=%t released=%t: %v", stage, pasted, released, err)
			}
		})
	}
}

func TestVideoIdleInhibitor(t *testing.T) {
	xvfb(t, true)
	err := Run(ui.Options{Width: 100, Height: 100}, func(f ui.Frame) (*image.RGBA, bool, error) {
		c := f.Window.(*client)
		f.InhibitIdle(true)
		f.InhibitIdle(true)
		if !c.idleSupported || !c.inhibited {
			t.Fatal("missing Xvfb screen saver suspension")
		}
		f.InhibitIdle(false)
		if c.inhibited {
			t.Fatal("still suspended after pause")
		}
		return nil, true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestHiddenCursor(t *testing.T) {
	xvfb(t, true)
	err := Run(ui.Options{Width: 100, Height: 100}, func(f ui.Frame) (*image.RGBA, bool, error) {
		c := f.Window.(*client)
		f.SetCursor(ui.Hidden)
		id := c.cursors[ui.Hidden]
		if id == 0 || c.cursor != ui.Hidden {
			t.Fatal("no invisible cursor")
		}
		f.SetCursor(ui.Default)
		if c.cursor != ui.Default {
			t.Fatal("pointer not restored")
		}
		f.SetCursor(ui.Hidden)
		if c.cursors[ui.Hidden] != id {
			t.Fatal("blank cursor not reused")
		}
		return nil, true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestHiddenWake(t *testing.T) {
	xvfb(t, true)
	var wake func()
	var dispatched bool
	opts := ui.Options{Width: 100, Height: 100, FrameInterval: time.Hour, SetWake: func(fn func()) { wake = fn }, Dispatch: func() bool { dispatched = true; return true }}
	err := Run(opts, func(f ui.Frame) (*image.RGBA, bool, error) {
		c := f.Window.(*client)
		if err := x.UnmapWindowChecked(c.conn, c.win).Check(); err != nil {
			return nil, false, err
		}
		go wake()
		return image.NewRGBA(image.Rect(0, 0, 100, 100)), false, nil
	})
	if err != nil || !dispatched || wake != nil {
		t.Fatalf("dispatch=%t err=%v", dispatched, err)
	}
}

func TestOnDemandWake(t *testing.T) {
	xvfb(t, true)
	var wake func()
	var dispatched bool
	opts := ui.Options{Width: 100, Height: 100, OnDemand: true, FrameInterval: time.Millisecond,
		SetWake: func(fn func()) { wake = fn }, Dispatch: func() bool { dispatched = true; return false }}
	pixels := image.NewRGBA(image.Rect(0, 0, 100, 100))
	frames := 0
	var timer *time.Timer
	err := Run(opts, func(f ui.Frame) (*image.RGBA, bool, error) {
		frames++
		if frames == 1 {
			timer = time.AfterFunc(180*time.Millisecond, wake)
		}
		f.Damage(image.Rectangle{})
		if frames > 20 {
			return nil, true, fmt.Errorf("periodic redraws continued")
		}
		return pixels, dispatched, nil
	})
	if timer != nil {
		timer.Stop()
	}
	if err != nil || !dispatched || frames < 3 {
		t.Fatal(frames, dispatched, err)
	}
	t.Logf("%d draws including startup and worker wake", frames)
}

func TestResizeStream(t *testing.T) {
	xvfb(t, true)
	// Resize while uploading every frame. Verify each upload from the
	// server side before issuing another, including odd widths and a shrink.
	const steps = 192
	frame := 0
	var last shm.Seg
	var segments int
	p := image.NewRGBA(image.Rect(0, 0, 800, 400))
	err := Run(ui.Options{Width: 700, Height: 400, FrameInterval: time.Millisecond}, func(f ui.Frame) (*image.RGBA, bool, error) {
		c := f.Window.(*client)
		if c.buffer.busy {
			t.Fatal("drawing into a busy SHM segment")
		}
		if c.buffer.seg != last {
			last = c.buffer.seg
			segments++
		}
		if frame > 0 {
			r, err := x.GetImage(c.conn, x.ImageFormatZPixmap, x.Drawable(c.win), 0, 0, 1, 1, ^uint32(0)).Reply()
			if err != nil || r.Data[2] != byte(frame) {
				t.Fatalf("frame %d: stale or missing pixel (%v)", frame, err)
			}
		}
		if frame == steps {
			if segments > 4 || len(c.buffer.data) > 4*320*400 {
				t.Fatalf("segments=%d retained=%d", segments, len(c.buffer.data))
			}
			return nil, true, nil
		}
		frame++
		width := 700 + frame%64
		if frame >= steps-2 {
			width = 320
		}
		x.ConfigureWindow(c.conn, c.win, x.ConfigWindowWidth, []uint32{uint32(width)})
		p.SetRGBA(0, 0, color.RGBA{R: byte(frame), A: 255})
		return p.SubImage(image.Rect(0, 0, f.Width, f.Height)).(*image.RGBA), false, nil
	})
	if err != nil || frame != steps {
		t.Fatalf("frames=%d: %v", frame, err)
	}
}

func TestGLESExpose(t *testing.T) {
	if os.Getenv("GOI_GLES_LIVE") != "1" {
		t.Skip("requires EGL")
	}
	for _, shm := range []bool{false, true} {
		t.Run(fmt.Sprintf("shared=%t", shm), func(t *testing.T) {
			xvfb(t, shm)
			gpu, err := gles.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer gpu.Close()
			var enc render.Encoder
			var history render.History
			enc.ResetAtlas()
			o := ui.Options{Width: 513, Height: 301, FrameInterval: time.Millisecond, ReadPixels: gpu.ReadPixels}
			stage := 0
			err = Run(o, func(f ui.Frame) (*image.RGBA, bool, error) {
				c := f.Window.(*client)
				if stage == 1 || stage == 3 {
					r, err := x.GetImage(c.conn, x.ImageFormatZPixmap, x.Drawable(c.win), 509, 298, 1, 1, ^uint32(0)).Reply()
					if err != nil || xgb.Get32(r.Data)&0xffffff != 0x1f32cf {
						t.Fatalf("stage %d: %v %v", stage, r, err)
					}
					if stage == 3 {
						return nil, true, nil
					}
					// Overwrite the server pixel and request an expose. The
					// display list remains unchanged; only the pbuffer has it.
					x.PutImage(c.conn, x.ImageFormatZPixmap, x.Drawable(c.win), c.gc, 1, 1, 509, 298, 0, c.screen.RootDepth, make([]byte, 4))
					e := x.ExposeEvent{Window: c.win, X: 509, Y: 298, Width: 1, Height: 1}
					x.SendEvent(c.conn, false, c.win, x.EventMaskExposure, string(e.Bytes()))
					stage = 2
				} else if stage == 2 && !c.exposed.Empty() {
					stage = 3
				}
				enc.Begin(f.Width, f.Height, 1)
				enc.SetDrawColor(31, 50, 207, 255)
				enc.Clear()
				dirty, err := gpu.RenderSurface(&enc.Frame, &history)
				if err != nil {
					return nil, false, err
				}
				if (stage > 0) != dirty.Empty() {
					t.Fatalf("stage %d: damage %v", stage, dirty)
				}
				f.Damage(dirty)
				if stage == 0 {
					stage++
				}
				return nil, false, nil
			})
			if err != nil || stage != 3 {
				t.Fatalf("stage %d: %v", stage, err)
			}
		})
	}
}

func TestX11DecorationScale(t *testing.T) {
	xvfb(t, true)
	conn, err := xgb.NewConn()
	if err != nil {
		t.Fatal(err)
	}
	root := x.Setup(conn).DefaultScreen(conn).Root
	resources := []byte("Xft.dpi:\t144\n")
	err = x.ChangePropertyChecked(conn, x.PropModeReplace, root, x.AtomResourceManager, x.AtomString, 8, uint32(len(resources)), resources).Check()
	conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	opts := ui.Options{Width: 300, Height: 200, MinWidth: 200, MinHeight: 150, BarHeight: 32, ForceClient: true}
	err = Run(opts, func(f ui.Frame) (*image.RGBA, bool, error) {
		c := f.Window.(*client)
		if f.CoordinateScale != 1.5 || f.Width != 450 || f.Height != 348 || f.BarHeight != 48 {
			t.Fatalf("frame %dx%d bar=%d scale=%g", f.Width, f.Height, f.BarHeight, f.CoordinateScale)
		}
		hints, err := x.GetProperty(c.conn, false, c.win, x.AtomWmNormalHints, x.AtomWmSizeHints, 0, 18).Reply()
		if err != nil || len(hints.Value) != 72 || xgb.Get32(hints.Value[20:]) != 300 || xgb.Get32(hints.Value[24:]) != 273 {
			t.Fatalf("size hints: %v, %v", hints, err)
		}
		for _, dpi := range []int{120, 192, 96} {
			data := []byte(fmt.Sprintf("Xft.dpi: %d\n", dpi))
			x.ChangeProperty(c.conn, x.PropModeReplace, root, x.AtomResourceManager, x.AtomString, 8, uint32(len(data)), data)
			if err := c.event(x.PropertyNotifyEvent{Window: root, Atom: x.AtomResourceManager}); err != nil || c.frame.CoordinateScale != float32(dpi)/96 || c.frame.BarHeight != dpi/3 || c.opts.MinWidth != 200*dpi/96 {
				t.Fatal("live DPI", dpi, err)
			}
		}
		return nil, true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func BenchmarkPack(b *testing.B) {
	for _, size := range []image.Point{{1920, 1080}, {3840, 2160}, {128, 32}} {
		b.Run(fmt.Sprintf("%dx%d", size.X, size.Y), func(b *testing.B) {
			src := image.NewRGBA(image.Rectangle{Max: size})
			dst := make([]byte, len(src.Pix))
			b.SetBytes(int64(len(dst)))
			for b.Loop() {
				pack(dst, src, src.Rect)
			}
		})
	}
}
