//go:build !sdl3

package goi_test

import (
	"bytes"
	"image"
	"math"
	"testing"
	"time"

	"github.com/loissascha/goi"
)

func testWindow(t *testing.T, o goi.HeadlessOptions, frame func(*goi.UI)) (*goi.Headless, func() *image.RGBA) {
	t.Helper()
	h, err := goi.NewHeadless(o, frame)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	draw := func() *image.RGBA {
		t.Helper()
		img, err := h.Draw()
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	return h, draw
}

func TestHeadlessActions(t *testing.T) {
	var draft string
	var saved, checked bool
	h, draw := testWindow(t, goi.HeadlessOptions{}, func(u *goi.UI) {
		u.Window().SetTitle("Draft")
		u.TextField("title", "Title", &draft)
		u.Scope("row", func(row *goi.UI) { row.Checkbox("check", "Ready", &checked) })
		u.Disabled(!checked, func(p *goi.UI) {
			if p.Button("save", "Save") || p.Shortcut(goi.ModShortcut, 'S') {
				saved = true
			}
		})
		if u.Button("exit", "Exit") {
			u.Close()
		}
	})
	draw()
	if h.Click("save") == nil || h.Click("check") == nil {
		t.Fatal("disabled or wrong scope")
	}
	h.Press(goi.KeyTab, 0)
	h.Text("lake")
	draw()
	h.Press('A', goi.ModShortcut)
	h.Press('C', goi.ModShortcut)
	draw()
	h.Press(goi.KeyEnd, 0)
	h.Press('V', goi.ModShortcut)
	draw()
	if draft != "lakelake" {
		t.Fatal(draft)
	}
	if err := h.Click("check", "row"); err != nil {
		t.Fatal(err)
	}
	draw()
	h.Press('s', goi.ModShortcut)
	draw()
	if !saved || !checked {
		t.Fatal("missing shortcut or activation")
	}
	if err := h.Click("exit"); err != nil {
		t.Fatal(err)
	}
	draw()
	if !h.Closed() {
		t.Fatal("close request lost")
	}
	if _, err := h.Draw(); err == nil {
		t.Fatal("draw after close")
	}
	h.Close()
}

func TestHeadlessClock(t *testing.T) {
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	show := true
	frame := func(u *goi.UI) {
		if u.Scale() != 1.5 || u.Window().State().Backend != "headless" {
			t.Fatal("window state")
		}
		u.Spinner("Busy")
		if show {
			u.Toast("Starting", time.Second)
			show = false
		}
	}
	o := goi.HeadlessOptions{Width: 320, Height: 180, Scale: 1.5, Time: start}
	h, draw := testWindow(t, o, frame)
	first := draw()
	if first.Bounds() != image.Rect(0, 0, 480, 270) || !bytes.Equal(first.Pix, draw().Pix) {
		t.Fatal("frozen clock")
	}
	h.Advance(80 * time.Millisecond)
	if bytes.Equal(first.Pix, draw().Pix) {
		t.Fatal("spinner did not advance or screenshot was reused")
	}
	h.Advance(time.Second)
	_, later := testWindow(t, goi.HeadlessOptions{Width: 320, Height: 180, Scale: 1.5, Time: start.Add(1080 * time.Millisecond)}, frame)
	if !bytes.Equal(draw().Pix, later().Pix) {
		t.Fatal("toast did not expire or clocks differ")
	}
}

func TestHeadlessScrollAndDrag(t *testing.T) {
	var value float32
	h, draw := testWindow(t, goi.HeadlessOptions{Width: 320, Height: 150}, func(u *goi.UI) {
		u.Slider("q", &value, 0, 100)
		u.Space(260)
		u.Button("last", "Last")
	})
	draw()
	h.Move(45, 34)
	h.Button(true)
	h.Move(250, 34)
	h.Button(false)
	draw()
	if value < 70 || h.Click("last") == nil {
		t.Fatal(value)
	}
	h.Scroll(0, 500)
	draw()
	if err := h.Click("last"); err != nil {
		t.Fatal(err)
	}
}

func TestHeadlessInvalidOptions(t *testing.T) {
	for _, o := range []goi.HeadlessOptions{{Width: -1}, {Height: 999999}, {Scale: float32(math.NaN())}, {Font: []byte("bad")}} {
		if _, err := goi.NewHeadless(o, func(*goi.UI) {}); err == nil {
			t.Fatal(o)
		}
	}
}
