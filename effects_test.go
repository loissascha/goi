//go:build !sdl3

package goi

import (
	"bytes"
	"testing"
	"time"
)

func TestAnimationRetarget(t *testing.T) {
	var a Animation
	var value float32
	target := float32(1)
	reduced := false
	v, err := NewHeadless(HeadlessOptions{Width: 100, Height: 100}, func(u *UI) {
		u.SetAccessibility(AccessibilityOptions{ReducedMotion: reduced})
		value = u.Animate(&a, target, time.Second, Linear)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	check := func(d time.Duration, want float32) {
		t.Helper()
		v.Advance(d)
		if _, err := v.Draw(); err != nil || value != want {
			t.Fatal(value, want, err)
		}
	}
	check(0, 0)
	check(time.Second/2, .5)
	target = 0
	check(0, .5)
	check(time.Second/2, .25)
	check(time.Second, 0)
	reduced = true
	target = 1
	check(0, 1)
	for _, tt := range []struct {
		curve Easing
		mid   float32
	}{{Linear, .5}, {EaseInOut, .5}, {EaseOut, .875}} {
		a = Animation{duration: time.Second, target: 1, curve: tt.curve}
		if a.At(a.start.Add(time.Second/2)) != tt.mid {
			t.Fatal(tt)
		}
	}
}

func TestTooltipPresenter(t *testing.T) {
	var shown TooltipInfo
	var over bool
	replace := true
	v, err := NewHeadless(HeadlessOptions{Width: 220, Height: 160, Scale: 1.25}, func(u *UI) {
		u.SetTooltipPresenter(func(info TooltipInfo) bool { shown = info; return replace })
		u.Button("files", "Files")
		over = u.Hovered("files")
		u.Tooltip("files", "Open files", TooltipOptions{Delay: 2 * time.Second})
	})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	draw := func() []byte {
		img, err := v.Draw()
		if err != nil {
			t.Fatal(err)
		}
		return img.Pix
	}
	draw()
	v.Move(45, 34)
	draw()
	v.Advance(1999 * time.Millisecond)
	draw()
	if !over || shown.Text != "" {
		t.Fatal("early tooltip", over, shown.Text)
	}
	v.Advance(time.Millisecond)
	native := draw()
	if shown.Text != "Open files" || shown.Anchor.X != 20 || shown.Width <= 20 {
		t.Fatal(shown)
	}
	replace = false
	if bytes.Equal(native, draw()) {
		t.Fatal("no inline fallback")
	}
	v.Move(-1, -1)
	draw()
	if over || shown.Text != "" {
		t.Fatal("stale tooltip")
	}
}

func TestPanelElevation(t *testing.T) {
	if Dark().Elevation(1).Color.A <= Light().Elevation(1).Color.A || Light().Elevation(0) != (Shadow{}) {
		t.Fatal("theme presets")
	}
	theme := Light()
	v, err := NewHeadless(HeadlessOptions{Width: 120, Height: 100, Theme: &theme}, func(u *UI) {
		u.Panel(PanelStyle{Radius: 8, MinHeight: 40, Shadow: u.Theme.Elevation(2), Background: Solid(u.Theme.Accent)}, func(*UI) {})
	})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	img, err := v.Draw()
	if err != nil {
		t.Fatal(err)
	}
	inner, mid, outer := img.RGBAAt(60, 63).R, img.RGBAAt(60, 67).R, img.RGBAAt(60, 74).R
	if !(inner < mid && mid < outer && outer == theme.Background.R) || img.RGBAAt(60, 40).R != theme.Accent.R {
		t.Fatal("shadow falloff or paint order", inner, mid, outer, img.RGBAAt(60, 40))
	}
}

func BenchmarkPanelShadow(b *testing.B) {
	for _, name := range []string{"plain", "elevated"} {
		b.Run(name, func(b *testing.B) {
			style := PanelStyle{Radius: 16, MinHeight: 60, Padding: 8}
			if name == "elevated" {
				style.Shadow = Dark().Elevation(2)
			}
			_, draw := widgetFrames(b, func(u *UI) { u.Panel(style, func(p *UI) { p.Button("files", "Files") }) })
			for b.Loop() {
				draw()
			}
		})
	}
}

func BenchmarkAnimationSample(b *testing.B) {
	a := Animation{duration: time.Second, target: 1}
	now := a.start.Add(time.Second / 2)
	for b.Loop() {
		a.At(now)
	}
}
