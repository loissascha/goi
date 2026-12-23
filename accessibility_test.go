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

func focusFrames(t *testing.T, frame func(*UI)) (*windowState, *Renderer, func()) {
	cache, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cache.close() })
	s := &windowState{cache: cache, theme: Dark(), frame: frame}
	r := &Renderer{}
	r.commands.ResetAtlas()
	draw := func() {
		r.commands.Begin(400, 300, 1)
		if _, _, err := s.draw(r, 400, 300, 1); err != nil {
			t.Fatal(err)
		}
		software.Rasterize(&r.commands.Frame)
	}
	return s, r, draw
}

func TestGridFocusIndicator(t *testing.T) {
	var selection Selection
	var style ListStyle
	var prefs AccessibilityOptions
	s, r, draw := focusFrames(t, func(u *UI) {
		u.SetAccessibility(prefs)
		u.GridView("grid", nil, &selection, 120, CollectionOptions{Style: style})
	})
	draw()
	s.button(60, 80, true)
	s.button(60, 80, false)
	check := func(bar, edge color.RGBA) {
		t.Helper()
		draw()
		p := r.commands.Frame.Pixels
		if a, b := p.RGBAAt(22, 80), p.RGBAAt(90, 20); a != bar || b != edge {
			t.Fatalf("bar %v, edge %v; want %v, %v", a, b, bar, edge)
		}
	}
	accent, surface := color.RGBA(s.theme.Accent), color.RGBA(s.theme.Surface)
	check(accent, surface)
	s.theme.FocusIndicator = FocusNone
	check(surface, surface)
	style.FocusIndicator = FocusBar
	check(accent, surface)
	style.FocusIndicator = FocusOutline
	check(surface, accent)
	s.theme.FocusIndicator = FocusBar
	style.FocusIndicator = FocusNone
	check(surface, surface)
	prefs.AlwaysShowFocus = true
	check(color.RGBA{A: 255}, color.RGBA{255, 255, 255, 255})
	prefs.AlwaysShowFocus = false
	s.tab(false, 300)
	check(color.RGBA{A: 255}, color.RGBA{255, 255, 255, 255})
	style.KeyboardFocus = FocusNone
	check(surface, surface)
	style.KeyboardFocus = FocusBar
	check(accent, surface)
	style.KeyboardFocus = FocusOutline
	check(surface, accent)
	s.dpad(keyNone, 300)
	style.KeyboardFocus = FocusNone
	check(surface, surface)
	prefs.AlwaysShowFocus = true
	check(color.RGBA{A: 255}, color.RGBA{255, 255, 255, 255})
}

func TestTabFocusPixels(t *testing.T) {
	page := 1
	var style TabsStyle
	var prefs AccessibilityOptions
	s, r, draw := focusFrames(t, func(u *UI) {
		u.SetAccessibility(prefs)
		u.Tabs("pages", []string{"Home", "Shows", "Movies"}, &page, style)
	})
	draw()
	s.tab(false, 300)
	white := color.RGBA{255, 255, 255, 255}
	surface := color.RGBA(s.theme.Surface)
	check := func(index int, want color.RGBA) {
		t.Helper()
		b := s.targets[0].tabs[index].box
		if got := r.commands.Frame.Pixels.RGBAAt(int(b.X+20), int(b.Y)); got != want {
			t.Fatalf("tab %d edge: got %v, want %v", index, got, want)
		}
	}
	draw()
	check(0, surface)
	check(1, white)
	s.backendInput().Key(keyRight, false)
	draw()
	check(1, surface)
	check(2, white)
	style = TabsStyle{KeyboardFocus: FocusNone, FocusBackground: Solid(s.theme.Hover), FocusText: s.theme.Text}
	draw()
	check(2, color.RGBA(s.theme.Hover))
	s.dpad(keyLeft, 300)
	draw()
	check(1, color.RGBA(s.theme.Hover))
	check(2, surface)
	b := s.targets[0].box
	if page != 2 || r.commands.Frame.Pixels.RGBAAt(int(b.X+b.W-20), int(b.Y+b.H-1)) != color.RGBA(s.theme.Accent) {
		t.Fatal("browsing should preserve the selected page and underline")
	}
	prefs.AlwaysShowFocus = true
	draw()
	check(1, white)
	check(2, surface)
}

func TestFocusRingPixels(t *testing.T) {
	var prefs AccessibilityOptions
	s, r, draw := focusFrames(t, func(u *UI) {
		u.SetAccessibility(prefs)
		u.ScrollArea("view", 26, nil, func(body *UI) {
			body.Widget("custom", 52, func(c WidgetContext) error {
				return c.UI.DrawRect(c.Bounds, Color{G: 125, A: 255})
			})
		})
	})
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
