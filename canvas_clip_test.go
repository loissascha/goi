//go:build !sdl3

package goi

import "testing"

func TestCanvasBorderFractionalScroll(t *testing.T) {
	b := Rect{X: 20, Y: 40, W: 60, H: 30}
	h, err := NewHeadless(HeadlessOptions{Width: 100, Height: 100, Scale: 3}, func(u *UI) {
		u.canvas(b, func(_ *Renderer, r Rect) error {
			return u.DrawBorder(r, Color{R: 255, A: 255}, 1)
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	for i := range 16 {
		b.Y = 40 - float32(i)/8
		img, err := h.Draw()
		if err != nil {
			t.Fatal(err)
		}
		rows := 0
		for y := 180; y < 225; y++ {
			if img.RGBAAt(150, y).R == 255 {
				rows++
			}
		}
		if rows != 3 {
			t.Fatalf("Y=%v: bottom border covers %d pixels, want 3", b.Y, rows)
		}
	}
}
