//go:build !sdl3

package goi

import (
	"fmt"
	"image/color"
	"math"
	"testing"

	"github.com/loissascha/goi/internal/render/software"
)

func TestKeyboardStopsAndIndentEscape(t *testing.T) {
	text := "work"
	s, draw := widgetFrames(t, func(u *UI) {
		u.Button("before", "Before")
		u.Disabled(true, func(d *UI) { d.Button("disabled", "Disabled") })
		u.Widget("hidden", 0, nil)
		u.TextArea("edit", "", &text, 90, TextAreaOptions{Indent: 2})
		u.Button("after", "After")
	})
	for _, reverse := range []bool{false, true} {
		s.focus = ""
		s.tab(reverse, 300)
		s.tab(reverse, 300)
		if !s.keyboardFocus || s.focus != "edit" {
			t.Fatal(s.focus)
		}
		s.tab(false, 300)
		draw()
		if s.focus != "edit" || text != "work  " {
			t.Fatal(s.focus, text)
		}
		s.escape()
		draw()
		s.tab(reverse, 300)
		want := "after"
		if reverse {
			want = "before"
		}
		if s.focus != want {
			t.Fatalf("got %q want %q", s.focus, want)
		}
		text = "work"
	}
}

func TestModalInitialTabStop(t *testing.T) {
	open := false
	n := 1
	s, draw := widgetFrames(t, func(u *UI) {
		u.Button("open", "Open")
		u.Modal("dialog", &open, ModalOptions{}, func(m *UI) {
			m.NumberField("value", &n, 0, 10, NumberFieldOptions{DragSpeed: 1, HideButtons: true})
			m.Button("ok", "OK")
		})
	})
	s.tab(false, 300)
	open = true
	draw()
	if s.focus != "value" {
		t.Fatal(s.focus)
	}
	s.tab(true, 300)
	if s.focus != "ok" {
		t.Fatal(s.focus)
	}
	s.escape()
	draw()
	if s.focus != "open" || !s.keyboardFocus {
		t.Fatal(s.focus)
	}
}

func TestRapidTabReveal(t *testing.T) {
	s, draw := widgetFrames(t, func(u *UI) {
		for i := range 24 {
			u.Button(fmt.Sprint(i), "Item")
		}
	})
	for range 12 {
		s.tab(false, 300)
	}
	draw()
	b := s.targets[11].box
	if b.Y < 0 || b.Y+b.H > 300 || s.focus != "11" {
		t.Fatal(s.scroll, b, s.focus)
	}
	for range 10 {
		s.tab(true, 300)
	}
	draw()
	b = s.targets[1].box
	if b.Y < 0 || b.Y+b.H > 300 || s.focus != "1" {
		t.Fatal(s.scroll, b, s.focus)
	}
}

func TestNestedTabRevealOversizeViewport(t *testing.T) {
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea("outer", 100, nil, func(o *UI) {
			o.ScrollArea("inner", 240, nil, func(i *UI) {
				i.Space(340)
				i.Button("last", "Last")
			})
		})
	})
	s.tab(false, 300)
	draw()
	if b := s.targets[0].box; b.H != s.theme.Height || b.Y+b.H > 120 {
		t.Fatal(b)
	}
}

func TestFocusRingPixels(t *testing.T) {
	cache, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.close()
	var prefs AccessibilityOptions
	s := windowState{cache: cache, theme: Dark(), frame: func(u *UI) {
		u.SetAccessibility(prefs)
		u.ScrollArea("view", 26, nil, func(body *UI) {
			body.Widget("custom", 52, func(c WidgetContext) error {
				return c.UI.DrawRect(c.Bounds, Color{G: 125, A: 255})
			})
		})
	}}
	r := &Renderer{}
	r.commands.ResetAtlas()
	draw := func() {
		r.commands.Begin(400, 300, 1)
		if _, _, err := s.draw(r, 400, 300, 1); err != nil {
			t.Fatal(err)
		}
		software.Rasterize(&r.commands.Frame)
	}
	draw()
	s.tab(false, 300)
	draw()
	check := func(ring bool) {
		t.Helper()
		p := r.commands.Frame.Pixels
		if got := p.RGBAAt(90, 20); (got == color.RGBA{255, 255, 255, 255}) != ring {
			t.Fatalf("ring %v: %v", ring, got)
		}
		if ring && p.RGBAAt(90, 22) != (color.RGBA{A: 255}) {
			t.Fatal("missing inner stroke")
		}
		if p.RGBAAt(90, 46) != color.RGBA(s.theme.Background) {
			t.Fatal("focus escaped clip")
		}
	}
	check(true)
	s.button(90, 30, true)
	s.button(90, 30, false)
	draw()
	check(false)
	prefs.AlwaysShowFocus = true
	draw()
	check(true)
}

func TestReducedMotionSpinner(t *testing.T) {
	s, draw := widgetFrames(t, func(u *UI) {
		u.SetAccessibility(AccessibilityOptions{ReducedMotion: true})
		u.Columns(2)[0].Spinner("Busy")
	})
	a := NewApp(AppOptions{})
	defer a.cancel()
	s.onDemand = true
	s.redraw = &redrawState{app: a}
	defer s.redraw.stop()
	draw()
	s.redraw.mu.Lock()
	defer s.redraw.mu.Unlock()
	if !s.redraw.deadline.IsZero() {
		t.Fatal("static spinner scheduled a frame")
	}
}

func TestHighContrastPalette(t *testing.T) {
	lum := func(c Color) float64 {
		f := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return .2126*f(c.R) + .7152*f(c.G) + .0722*f(c.B)
	}
	p := HighContrast()
	for _, pair := range [][2]Color{{p.Text, p.Background}, {p.Text, p.Surface}, {p.Muted, p.Hover}, {p.Accent, p.OnAccent}, {p.Text, p.Styles.TextField.Selection}} {
		if ratio := (lum(pair[0]) + .05) / (lum(pair[1]) + .05); ratio < 7 {
			t.Fatalf("%v: %.2f", pair, ratio)
		}
	}
}
