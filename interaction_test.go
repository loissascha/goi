//go:build !sdl3

package goi

import (
	"image"
	"testing"
	"time"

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
	if len(samples) != 4 || samples[0].Kind != PointerWheel || samples[1].Kind != PointerPress || samples[0].X != 10 || samples[3].X != 430 || samples[3].Time.Before(samples[0].Time) {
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

func TestOrderedStrokeAndKeyboard(t *testing.T) {
	var events []PointerSample
	var down, pressed, released, clicked bool
	var mods Modifiers
	s, draw := widgetFrames(t, func(u *UI) {
		state := u.Widget("paint", 80, nil, CanvasOptions{Samples: true, UseSpace: true, Cursor: CursorCrosshair})
		events = append(events[:0], state.Pointer.Samples()...)
		clicked, mods = state.Clicked, state.ClickModifiers
		down, pressed, released = u.KeyDown(KeySpace), u.KeyPressed(KeySpace), u.KeyReleased(KeySpace)
	})
	in := s.backendInput()
	in.Button(30, 40, true)
	in.Motion(60, 40)
	in.Motion(60, 60)
	in.Button(470, 60, false)
	draw()
	if len(events) != 4 || events[0].Kind != PointerPress || events[1].Y != 20 || events[2].Y != 40 || events[3].Kind != PointerRelease || events[3].X != 450 || events[3].Buttons != 0 || s.capture != "" {
		t.Fatal(events)
	}
	in.SetMods(ModShift)
	in.Button(30, 40, true)
	in.Button(30, 40, false)
	in.SetMods(0)
	in.Track(1, ' ', keySpace, true, false)
	draw()
	if !clicked || mods != ModShift || !down || !pressed || released || s.cursor() != CursorCrosshair {
		t.Fatal(clicked, mods, down, pressed, released)
	}
	in.Key(keySpace, false)
	in.Track(1, ' ', keySpace, true, true)
	draw()
	if clicked || !down || pressed {
		t.Fatal("Space repeated activation")
	}
	in.Track(1, 0, 0, false, false)
	draw()
	if down || !released {
		t.Fatal("missing release")
	}
	in.Track(1, ' ', keySpace, true, false)
	in.Button(30, 40, true)
	in.Auxiliary(30, 40, true, true)
	in.Blur()
	draw()
	if down || pressed || len(events) != 3 || events[2].Kind != PointerCancel || events[2].Button != LeftButton|MiddleButton {
		t.Fatal(events)
	}
}

func TestCustomEditing(t *testing.T) {
	text := "ab"
	e := TextEditor{Multiline: true, HitTest: func(_ string, x, y float32) int { return int(x / 10) }}
	s, draw := widgetFrames(t, func(u *UI) {
		u.Widget("text", 80, nil)
		u.EditText("text", &text, &e)
		if u.KeyDown('a') {
			t.Fatal("editor leaked key")
		}
		if u.TextIndexAt("é", 100) != 2 {
			t.Fatal("expected UTF-8 byte position")
		}
	})
	in := s.backendInput()
	in.Button(30, 40, true)
	in.Button(30, 40, false)
	in.Track(1, 'a', 0, true, false)
	in.Text("界")
	in.Key(keyEnter, false)
	in.Text("z")
	draw()
	if text != "a界\nzb" || e.Cursor != 6 {
		t.Fatal(text, e)
	}
	in.Key(keyUp, true)
	draw()
	if e.SelectedText(text) != "界\nz" {
		t.Fatal(e)
	}
	e.ReadOnly = true
	in.Key(keyDelete, false)
	in.Text("lost")
	draw()
	if text != "a界\nzb" {
		t.Fatal(text)
	}
}

func TestModalCloseTiming(t *testing.T) {
	open, after := true, false
	s, draw := widgetFrames(t, func(u *UI) {
		u.Modal("design", &open, ModalOptions{}, func(m *UI) {
			if m.Button("apply", "Apply") {
				m.CloseModal()
			}
		})
		after = open
	})
	s.send("apply", action{click: true})
	draw()
	if open || !after {
		t.Fatal(open, after)
	}
	draw()
	if s.modalID != "" {
		t.Fatal(s.modalID)
	}
	open = true
	draw()
	s.backendInput().Escape()
	draw()
	if open || after {
		t.Fatal(open, after)
	}
}

func TestPixelEdgesAndWake(t *testing.T) {
	a := NewApp(AppOptions{})
	defer a.cancel()
	s := &windowState{}
	s.redraw = &redrawState{app: a}
	defer s.redraw.stop()
	u := &UI{frameState: &frameState{window: s, scale: 1.25}}
	if b := u.SnapRect(Rect{X: 1, W: 1}); b.X != 0.8 || b.X+b.W != 2.4 {
		t.Fatal(b)
	}
	u.RequestRedrawAfter(time.Hour)
	u.RequestRedrawAfter(time.Millisecond)
	u.RequestRedrawAfter(time.Hour)
	select {
	case <-a.wake:
	case <-time.After(time.Second):
		t.Fatal("deadline missed")
	}
	w := u.Waker()
	go w.RequestRedraw()
	select {
	case <-a.wake:
	case <-time.After(time.Second):
		t.Fatal("worker wake missed")
	}
	s.redraw.stop()
	w.RequestRedraw()
	select {
	case <-a.wake:
		t.Fatal("wake after close")
	default:
	}
}

func TestNumberFieldSuffixes(t *testing.T) {
	s, _ := widgetFrames(t, func(u *UI) {
		u.w = 110
		a, b := 100, 8192
		u.NumberField("zoom", &a, 0, 100, NumberFieldOptions{Suffix: "%"})
		u.NumberField("width", &b, 1, 8192, NumberFieldOptions{Suffix: "px"})
	})
	if len(s.targets) != 2 || s.targets[1].full.W != 110 {
		t.Fatal(s.targets)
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

func TestDocumentCloseKey(t *testing.T) {
	bind := true
	var closed int
	s, draw := widgetFrames(t, func(u *UI) {
		if bind && u.Shortcut(ModShortcut, 'w') {
			closed++
		}
	})
	in := s.backendInput()
	if !in.HandlesCloseKey() {
		t.Fatal("missing document binding")
	}
	in.Command('w', ModShortcut, false)
	in.Command('w', ModShortcut, true)
	draw()
	bind = false
	draw()
	if closed != 1 || in.HandlesCloseKey() {
		t.Fatal("stale close binding", closed)
	}
	s.modalID = "confirm"
	if !in.HandlesCloseKey() {
		t.Fatal("close escaped modal")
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
