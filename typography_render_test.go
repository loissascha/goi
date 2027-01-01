//go:build !sdl3

package goi

import (
	"bytes"
	"testing"

	"github.com/go-fonts/dejavu/dejavusans"
)

func typographyScene(u *UI) {
	_ = u.DrawText("سلام e\u0301 שלום 123", Rect{X: 10, Y: 10, W: 92, H: 42}, LabelStyle{FontSize: 22, Text: Color{R: 255, A: 255}})
}

func TestTypographyPixels(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 2} {
		v, err := NewHeadless(HeadlessOptions{Width: 140, Height: 70, Scale: scale, Font: dejavusans.TTF}, typographyScene)
		if err != nil {
			t.Fatal(err)
		}
		defer v.Close()
		p, err := v.Draw()
		if err != nil {
			t.Fatal(err)
		}
		ink := 0
		for y := 0; y < p.Bounds().Dy(); y++ {
			for x := 0; x < p.Bounds().Dx(); x++ {
				c := p.RGBAAt(x, y)
				if c.R > 150 && c.G < 80 {
					ink++
					if x < int(10*scale) || x >= int(102*scale+1) || y < int(10*scale) || y >= int(52*scale+1) {
						t.Fatalf("ink outside clip at %d,%d", x, y)
					}
				}
			}
		}
		if ink < 40 {
			t.Fatalf("no shaped ink at scale %g", scale)
		}
		before := bytes.Clone(p.Pix)
		next, err := v.Draw()
		if err != nil || !bytes.Equal(before, next.Pix) {
			t.Fatal("warm frame changed", err)
		}
	}
}

func BenchmarkTypographyFrame(b *testing.B) {
	v, err := NewHeadless(HeadlessOptions{Width: 140, Height: 70, Font: dejavusans.TTF}, typographyScene)
	if err != nil {
		b.Fatal(err)
	}
	defer v.Close()
	if _, err := v.Draw(); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := v.Draw(); err != nil {
			b.Fatal(err)
		}
	}
}
