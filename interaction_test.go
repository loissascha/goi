//go:build !sdl3

package goi

import (
	"image"
	"testing"

	"github.com/loissascha/goi/internal/render"
)

func TestCanvasInputRouting(t *testing.T) {
	var p Pointer
	var samples []PointerSample
	s, draw := widgetFrames(t, func(u *UI) {
		u.InteractiveCanvas("view", 100, func(_ *Renderer, _ Rect, state Pointer) error {
			p = state
			samples = append(samples[:0], p.Samples()...)
			return nil
		}, CanvasOptions{CaptureWheel: true, Samples: true})
		u.Label("outside")
	})
	in := s.backendInput()
	in.SetPosition(30, 40)
	s.limit = 100
	in.Scroll(3.25, 8)
	in.SetMods(ModShift)
	in.Auxiliary(30, 40, true, true)
	in.Motion(31, 42)
	in.Motion(450, 60)
	if s.scroll != 0 {
		t.Fatal("wheel leaked to parent")
	}
	draw()
	if !p.JustPressed(MiddleButton) || !p.Down(MiddleButton) || p.Hovered || p.DeltaX != 420 || p.WheelY != 8 || p.WheelX != 3.25 || !p.Modifiers.Shift() {
		t.Fatalf("drag: %+v", p)
	}
	if len(samples) != 3 || samples[0].X != 10 || samples[2].X != 430 || samples[2].Time.Before(samples[0].Time) {
		t.Fatalf("samples: %+v", samples)
	}
	in.Auxiliary(450, 60, true, false)
	draw()
	if !p.JustReleased(MiddleButton) || p.Buttons != 0 || p.WheelY != 0 || p.DeltaX != 0 {
		t.Fatalf("release: %+v", p)
	}
	draw()
	if p.Released != 0 || len(samples) != 0 {
		t.Fatal("input replayed")
	}
	s.limit = 100
	in.SetPosition(30, 155)
	in.Scroll(0, 12)
	if s.scroll != 12 {
		t.Fatal("parent did not scroll")
	}
	in.Pen(PenState{ID: 5, InRange: true, HasPressure: true})
	in.Button(30, 40, true)
	draw()
	if p.Device != DevicePen || !p.Pen.HasPressure || p.Pen.Pressure != 0 || !p.Held {
		t.Fatalf("zero pressure: %+v", p)
	}
	in.Blur()
	draw()
	if !p.Cancelled || p.Held || p.Pen.HasPressure || p.Modifiers != 0 {
		t.Fatalf("blur: %+v", p)
	}
}

func TestScopedShortcuts(t *testing.T) {
	var text string
	var saves, local, global int
	s, draw := widgetFrames(t, func(u *UI) {
		u.MenuBar("menu", []MenuItem{{Label: "File", Submenu: []MenuItem{{Label: "Save", Shortcut: Shortcut{Key: 'S', Mods: ModShortcut}, Action: func() { saves++ }}}}})
		if u.Shortcut(0, 'b') {
			global++
		}
		u.Widget("canvas", 40, nil)
		if u.LocalShortcut("canvas", 0, 'B') {
			local++
		}
		u.TextField("edit", "", &text)
	})
	in := s.backendInput()
	s.focus = "canvas"
	in.Command('b', 0, false)
	in.Command('b', 0, true)
	in.Command('s', ModShortcut, false)
	draw()
	draw()
	if local != 1 || global != 0 || saves != 1 {
		t.Fatalf("got local=%d global=%d saves=%d", local, global, saves)
	}
	s.focus = "edit"
	in.Command('b', 0, false)
	in.Command('z', ModShortcut, false)
	in.Text("b")
	in.Command('s', ModShortcut, false)
	if len(s.shortcuts) != 1 {
		t.Fatal("editing keys leaked")
	}
	draw()
	if text != "b" || saves != 2 || global != 0 {
		t.Fatal("editor precedence")
	}
	s.focus = ""
	in.Command('b', 0, false)
	draw()
	if global != 1 {
		t.Fatal("window binding not active")
	}
}

func TestCloseVeto(t *testing.T) {
	a := NewApp(AppOptions{})
	defer a.cancel()
	a.active = true
	s := &windowState{app: a}
	calls := 0
	config := s.backendConfig(Options{OnCloseRequest: func() bool { calls++; return false }})
	a.Quit()
	if config.Dispatch() || config.Dispatch() || calls != 1 || a.ctx.Err() != nil {
		t.Fatal("quit not deferred exactly once")
	}
	u := &UI{frameState: &frameState{window: s}}
	u.CancelClose()
	if s.deferredQuit {
		t.Fatal("quit not canceled")
	}
	a.Quit()
	if config.Dispatch() {
		t.Fatal("quit not vetoed")
	}
	u.ConfirmClose()
	if !u.closed || !u.confirmed || a.ctx.Err() == nil {
		t.Fatal("deferred quit lost")
	}
}

func TestNumberFieldResponsiveButtons(t *testing.T) {
	n := 256
	s, draw := widgetFrames(t, func(u *UI) {
		u.w = 92
		u.NumberField("small", &n, 0, 999)
		u.w = 300
		u.NumberField("large", &n, 0, 999)
	})
	if len(s.targets) != 4 || s.targets[0].full.W != 92 {
		t.Fatalf("unexpected fields: %+v", s.targets)
	}
	s.focus = "small"
	s.backendInput().Key(keyUp, false)
	draw()
	if n != 257 {
		t.Fatal("narrow field lost keyboard stepping")
	}
}

func TestDynamicImageDirtyRegion(t *testing.T) {
	src := image.NewNRGBA(image.Rect(3, 4, 10, 12))
	d := NewDynamicImage(src)
	var tex *Texture
	var r *Renderer
	_, draw := widgetFrames(t, func(u *UI) {
		var err error
		r = u.r
		tex, err = u.ImageTexture(d)
		if err != nil {
			t.Fatal(err)
		}
	})
	before := tex
	src.SetNRGBA(3, 4, Color{R: 2, A: 255})
	src.SetNRGBA(5, 6, Color{R: 8, A: 255})
	d.MarkDirtyRect(image.Rect(2, 3, 4, 5))
	draw()
	frame := &r.commands.Frame
	p := tex.bounds.Min
	if tex != before || frame.Atlas.RGBAAt(p.X, p.Y).R != 2 || frame.Atlas.RGBAAt(p.X+2, p.Y+2).R != 0 {
		t.Fatal("partial update missed or copied too much")
	}
	version := frame.ImageVersion
	draw()
	if frame.ImageVersion != version {
		t.Fatal("unchanged image recopied")
	}
	d.MarkDirty()
	draw()
	if frame.Atlas.RGBAAt(p.X+2, p.Y+2).R != 8 {
		t.Fatal("full update missed")
	}
}

func BenchmarkViewportPixels(b *testing.B) {
	for _, name := range []string{"unchanged", "snapshot", "reuse", "patch32"} {
		b.Run(name, func(b *testing.B) {
			var enc render.Encoder
			enc.ResetAtlas()
			src := image.NewNRGBA(image.Rect(0, 0, 800, 640))
			enc.Begin(800, 640, 1)
			prev, err := enc.PlaceImage(src, image.Rectangle{}, image.Rectangle{})
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				enc.Begin(800, 640, 1)
				pixels, dirty, last := src, src.Bounds(), prev
				switch name {
				case "unchanged":
					dirty = image.Rectangle{}
				case "snapshot":
					pixels = image.NewNRGBA(src.Bounds())
					copy(pixels.Pix, src.Pix)
					last = image.Rectangle{}
				case "patch32":
					dirty = image.Rect(100, 100, 132, 132)
				}
				if _, err := enc.PlaceImage(pixels, last, dirty); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
