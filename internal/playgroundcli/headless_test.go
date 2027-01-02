//go:build !sdl3

package playgroundcli

import (
	"strings"
	"testing"

	"github.com/loissascha/goi"
)

func window(t testing.TB, frame func(*goi.UI)) (*goi.Headless, func()) {
	t.Helper()
	h, err := goi.NewHeadless(goi.HeadlessOptions{Width: 1280, Height: 800}, frame)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	draw := func() {
		if _, err := h.Draw(); err != nil {
			t.Fatal(err)
		}
	}
	draw()
	draw()
	return h, draw
}

func TestLive(t *testing.T) {
	a := newPlayground()
	h, draw := window(t, a.frame)
	d := &a.drafts[0]
	if !a.fit || a.width < 500 {
		t.Fatalf("expected fit, width %d", a.width)
	}
	sizes := d.live.tracks[0].sizes
	if sizes[0] != 132 || sizes[2] <= 0 || sizes[0]+sizes[1]+sizes[2] != float32(a.width)-56 {
		t.Fatal(sizes, a.width)
	}
	click := func(id string, scope ...string) {
		t.Helper()
		if err := h.Click(id, scope...); err != nil {
			t.Fatal(err)
		}
		draw()
	}
	click("tabs", "preview/0")
	h.Press(goi.KeyRight, 0)
	draw()
	click("show", "preview/0")
	if !d.live.tracks[1].visible {
		t.Fatal("missing nested track")
	}
	if !d.live.vars["enabled"].flag {
		t.Fatal("checkbox")
	}
	old := d.live
	click("code/0")
	edit := func(s string) {
		h.Press('a', goi.ModShortcut)
		h.Text(s)
		draw()
		draw()
	}
	edit("u.Label(\"hello\")\nu.Split(")
	if d.err == nil || !strings.Contains(d.err.Error(), "Line 2") || d.live != old {
		t.Fatal(d.err, d.source)
	}
	edit(strings.ReplaceAll(examples[0], `"Save"`, `"Save all changes"`))
	if d.err != nil || d.live.tracks[0].sizes[2] <= sizes[2] || !d.live.vars["enabled"].flag {
		t.Fatal(d.err, d.source)
	}
	click("reset")
	if d.live.tracks[1].visible {
		t.Fatal("stale nested track")
	}
	if d.live.vars["enabled"].flag || d.live.vars["page"].page != 0 {
		t.Fatal("reset")
	}
	click("width")
	edit("390")
	if a.fit || a.width != 390 {
		t.Fatalf("manual width: %d, fit %v", a.width, a.fit)
	}
	if d.live.tracks[0].sizes[1] >= sizes[1] {
		t.Fatal("flex did not shrink")
	}
	click("fit")
	if !a.fit || a.width <= 390 {
		t.Fatal("fit did not restore viewport")
	}
	click("sizes")
	h.Press(goi.KeyDown, 0)
	h.Press(goi.KeyEnter, 0)
	draw()
	draw()
	if a.fit || a.height <= 600 {
		t.Fatal("preset did not resize preview", a.width, a.height)
	}
	for i := range examples {
		a.selected = i
		a.theme = i % 3
		draw()
		draw()
	}
}

func TestResponsiveLayout(t *testing.T) {
	a := newPlayground()
	d := &a.drafts[0]
	d.source = `if u.AvailableWidth() < 500 {
		row := u.Columns(1)
		row[0].Label("compact")
	}
	if u.AvailableWidth() >= 500 {
		row := u.Columns(2)
		row[1].Label("wide")
	}`
	_, draw := window(t, a.frame)
	if d.err != nil {
		t.Fatal(d.err)
	}
	tracks := d.live.tracks
	if tracks[0].visible || !tracks[1].visible {
		t.Fatal("wide")
	}
	a.fit, a.width = false, 390
	draw()
	if !tracks[0].visible || tracks[1].visible {
		t.Fatal("compact")
	}
}

func BenchmarkFrame(b *testing.B) {
	a := newPlayground()
	_, draw := window(b, a.frame)
	for b.Loop() {
		draw()
	}
}
