//go:build !sdl3

package goi

import (
	"github.com/loissascha/goi/internal/render/software"
	"testing"
)

func BenchmarkColorWheelSoftware(b *testing.B) {
	r := &Renderer{}
	r.commands.ResetAtlas()
	p := pickerState{}
	p.sync(Color{R: 0, G: 255, B: 0, A: 255})
	u := UI{frameState: &frameState{r: r, scale: 1}}
	b.ReportAllocs()
	for b.Loop() {
		r.commands.Begin(220, 220, 1)
		if err := u.drawPlane(Rect{W: 220, H: 220}, p, false); err != nil {
			b.Fatal(err)
		}
		software.Rasterize(&r.commands.Frame)
	}
}

func TestColorHexDraft(t *testing.T) {
	c := Color{A: 123}
	var state WidgetState
	s, draw := widgetFrames(t, func(u *UI) {
		u.ColorPicker("c", &c, ColorPickerOptions{EditHex: true})
		state = u.State("c")
	})
	s.focus = "c/hex"
	s.send(s.focus, action{key: keySelectAll})
	s.send(s.focus, action{text: "FF88"})
	draw()
	if !state.EditStarted || c.A != 136 {
		t.Fatal(state, c)
	}
	s.send(s.focus, action{text: "00"})
	draw()
	if c != (Color{R: 255, G: 136, B: 0, A: 123}) {
		t.Fatal("intermediate alpha leaked", c)
	}
	s.send(s.focus, action{key: keyEnter})
	draw()
	if !state.EditCommitted {
		t.Fatal(state)
	}
	s.send(s.focus, action{key: keySelectAll})
	s.send(s.focus, action{text: "abc"})
	draw()
	s.escape()
	draw()
	if !state.EditCanceled || c != (Color{R: 255, G: 136, B: 0, A: 123}) {
		t.Fatal(state, c)
	}
}

func TestCompactColorPanel(t *testing.T) {
	original := Color{R: 0, G: 255, B: 0, A: 123}
	c := original
	var state WidgetState
	var changed bool
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea("scroll", 50, nil, func(v *UI) {
			v.Scope("s", func(v *UI) {
				changed = v.ColorPicker("c", &c, ColorPickerOptions{Mode: ColorPickerCompact, HideValue: true})
				state = v.State("c")
			})
			v.Space(200)
		})
		if u.Button("behind", "Behind") {
			t.Error("click leaked through panel")
		}
	})
	click := func(x, y float32) { s.button(x, y, true); s.button(x, y, false); draw() }
	click(40, 35)
	if !state.EditStarted || changed || s.colorPanel == nil || len(s.views) != 2 || !s.views[0].disabled {
		t.Fatal("open", state)
	}
	owner := s.colorPanel.owner
	b := s.targets[0].full
	if b.H != 200 || s.targets[0].id != owner+"/editor/plane" {
		t.Fatal("panel was clipped or unscoped")
	}
	s.button(b.X+100, b.Y+70, true)
	s.motion(b.X+100, b.Y-25)
	draw()
	if !changed || !state.Changed || state.EditCommitted || c != (Color{R: 255, G: 0, B: 0, A: 123}) {
		t.Fatal("live drag", state, c)
	}
	s.escape()
	draw()
	if c != original || !changed || !state.EditCanceled || s.focus != owner || s.colorPanel != nil {
		t.Fatal("cancel", state, c)
	}
	s.send(owner, action{key: keyEnter})
	draw()
	click(b.X+100, b.Y+100)
	if c != (Color{R: 255, G: 255, B: 255, A: 123}) {
		t.Fatal("center", c)
	}
	click(370, 91)
	if !state.EditCommitted || state.EditCanceled || s.focus != owner || s.colorPanel != nil {
		t.Fatal("commit", state)
	}
}

func TestColorWheelHueMemory(t *testing.T) {
	c := Color{R: 0, G: 0, B: 255, A: 77}
	var state WidgetState
	s, draw := widgetFrames(t, func(u *UI) { u.ColorWheel("w", &c, 160); state = u.State("w") })
	s.button(200, 100, true)
	s.button(200, 100, false)
	draw()
	if c != (Color{R: 255, G: 255, B: 255, A: 77}) || !state.EditStarted || !state.EditCommitted {
		t.Fatal(c, state)
	}
	s.send("w", action{key: keyEnd})
	draw()
	if c != (Color{R: 0, G: 0, B: 255, A: 77}) {
		t.Fatal(c)
	}
	s.button(200, 30, true)
	draw()
	s.escape()
	draw()
	if c != (Color{R: 0, G: 0, B: 255, A: 77}) || !state.EditCanceled {
		t.Fatal(c, state)
	}
}

func TestExpandedColorEntry(t *testing.T) {
	c := Color{A: 98}
	o := ColorPickerOptions{Mode: ColorPickerExpanded, Shape: ColorSquare, PickerSize: 60, HideAlpha: true, Palette: []Color{{R: 1, G: 2, B: 3, A: 4}}}
	s, draw := widgetFrames(t, func(u *UI) { u.ColorPicker("c", &c, o) })
	enter := func(id, text string) {
		s.focus = "c/editor/" + id
		s.send(s.focus, action{key: keySelectAll})
		s.send(s.focus, action{text: text})
		s.send(s.focus, action{key: keyEnter})
		draw()
	}
	enter("hex", "#F808")
	if c != (Color{R: 255, G: 136, B: 0, A: 98}) {
		t.Fatal(c)
	}
	for _, v := range []struct {
		id, text string
		want     Color
	}{
		{"RGB/G", "0", Color{R: 255, G: 0, B: 0, A: 98}},
		{"HSV/H", "120", Color{R: 0, G: 255, B: 0, A: 98}},
		{"HSL/L", "100", Color{R: 255, G: 255, B: 255, A: 98}},
	} {
		s.send("c/editor/format", action{key: keyRight})
		draw()
		enter(v.id, v.text)
		if c != v.want {
			t.Fatal(v.id, c)
		}
	}
	s.send("c/editor/palette/0", action{click: true})
	draw()
	if c != (Color{R: 1, G: 2, B: 3, A: 98}) {
		t.Fatal(c)
	}
}

func TestColorPickerInsideModal(t *testing.T) {
	open := true
	c := Color{A: 120}
	s, draw := widgetFrames(t, func(u *UI) {
		u.Modal("m", &open, ModalOptions{Width: 200, Height: 140, DismissOutside: true}, func(v *UI) {
			v.ColorPicker("picker", &c)
		})
	})
	s.button(140, 110, true)
	s.button(140, 110, false)
	draw()
	if s.colorPanel == nil {
		t.Fatal("slider preview")
	}
	b := s.targets[0].full
	s.button(b.X+100, 30, true)
	s.button(b.X+100, 30, false)
	draw()
	if !open || c == (Color{A: 120}) {
		t.Fatal("modal blocked panel")
	}
	s.escape()
	draw()
	if !open || s.colorPanel != nil || c != (Color{A: 120}) {
		t.Fatal("Escape should cancel only the picker")
	}
}
