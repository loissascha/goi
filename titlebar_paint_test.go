//go:build !sdl3 && ((linux && goiwayland) || (darwin && goicocoa))

package goi

import "testing"

func TestTitleBarClip(t *testing.T) {
	style := DefaultTitleBar(Dark())
	style.DrawBar = func(c TitleBarContext) error {
		c.Renderer.SetDrawColor(255, 0, 0, 255)
		return c.Renderer.RenderFillRect(&Rect{W: 500, H: 500})
	}
	b, _, err := newTitleBar(Options{Scale: 1, TitleBar: &style}, Dark())
	if err != nil {
		t.Fatal(err)
	}
	s := &windowState{window: WindowState{Resizable: true}}
	b.layout(250, 40, s.window)
	r := &Renderer{}
	r.atlas.reset()
	r.begin(500, 120, 2)
	r.SetDrawColor(0, 255, 0, 255)
	r.RenderFillRect(&Rect{W: 250, H: 60})
	if err := b.paint(r, s, 80); err != nil {
		t.Fatal(err)
	}
	r.rasterize()
	if r.pixels.RGBAAt(10, 79).R != 255 || r.pixels.RGBAAt(10, 80).G != 255 || r.pixels.RGBAAt(10, 199).G != 255 {
		t.Fatal("chrome and content overlapped at 2x")
	}
}
