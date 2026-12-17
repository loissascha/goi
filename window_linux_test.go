//go:build (goiwayland || goix11) && !sdl3

package goi

import (
	"os"
	"testing"

	wayland "github.com/loissascha/goi/internal/backend/linuxui"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/gles"
)

func BenchmarkWaylandFrame(b *testing.B) { benchmarkIncrementalFrame(b) }

func TestWaylandInputSurvivesSkippedDraws(t *testing.T) {
	cache, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.close()
	clicks := 0
	s := windowState{cache: cache, theme: Dark(), frame: func(u *UI) {
		if u.Button("add", "Add") {
			clicks++
		}
	}}
	r := &Renderer{}
	r.commands.ResetAtlas()
	draw := func() {
		r.commands.Begin(800, 400, 2)
		if _, _, err := s.draw(r, 400, 200, 2); err != nil {
			t.Fatal(err)
		}
	}
	draw()
	box := s.targets[0].box
	// Target the bottom edge at 2x app zoom; using the raw coordinates
	// would miss the widget. The entire click arrives between draws.
	in := s.backendInput()
	for _, e := range []wayland.Event{
		{Kind: wayland.Motion, X: 2 * (box.X + 1), Y: 2 * (box.Y + box.H - 1)},
		{Kind: wayland.Press}, {Kind: wayland.Release},
		{Kind: wayland.Press}, {Kind: wayland.Leave}, {Kind: wayland.Blur},
	} {
		wayland.Deliver(&in, e, 2, 200)
	}
	draw()
	draw()
	if clicks != 1 || s.capture != "" || s.focus != "" {
		t.Fatalf("clicks=%d capture=%q focus=%q", clicks, s.capture, s.focus)
	}
}

func TestWaylandPasteStaysWithFocusedEditor(t *testing.T) {
	s := windowState{}
	s.targets = []target{{id: "a", edit: true}, {id: "b", edit: true}}
	s.focus = "a"
	in := s.backendInput()
	wayland.Deliver(&in, wayland.Event{Kind: wayland.Key, Sym: 0xff09}, 1, 100)
	wayland.Deliver(&in, wayland.Event{Kind: wayland.Paste, Target: "a", Text: "private"}, 1, 100)
	if s.focus != "b" || len(s.actions) != 0 {
		t.Fatal("delayed paste followed focus")
	}
}

func BenchmarkGLESFrame(b *testing.B) {
	for _, mode := range []string{"full", "progress"} {
		b.Run(mode, func(b *testing.B) {
			var d *gles.Device
			var history render.History
			benchmarkFrames(b, func(b *testing.B, r *Renderer) {
				if d == nil {
					if os.Getenv("GOI_GLES_LIVE") != "1" {
						b.Skip("set GOI_GLES_LIVE=1 to exercise the local EGL driver")
					}
					var err error
					d, err = gles.Open()
					if err != nil {
						b.Fatal(err)
					}
					b.Cleanup(func() { d.Close(); d = nil })
				}
				if mode == "full" {
					history = render.History{}
				}
				if _, err := d.Render(&r.commands.Frame, &history); err != nil {
					b.Fatal(err)
				}
			}, true)
		})
	}
}
