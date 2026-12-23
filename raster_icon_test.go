//go:build !sdl3

package goi

import (
	"image"
	"image/color"
	"testing"
)

func TestRasterIcon(t *testing.T) {
	src := image.NewNRGBA(image.Rect(3, 5, 11, 13))
	for y := 5; y < 13; y++ {
		for x := 3; x < 11; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	icon, err := NewImageIcon(src)
	if err != nil {
		t.Fatal(err)
	}
	clear(src.Pix)
	green := Color{G: 255, A: 255}
	w, err := NewHeadless(HeadlessOptions{}, func(u *UI) {
		u.Icon(icon, 24, IconStyle{Tint: green})
		u.Icon(icon, 24, IconStyle{Mode: IconMonochrome, Tint: green})
		u.IconLabel(icon.Symbolic(), "Raster", LabelStyle{Text: green})
	})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	img, err := w.Draw()
	if err != nil {
		t.Fatal(err)
	}
	if img.RGBAAt(30, 30).R != 255 || img.RGBAAt(30, 62).G != 255 || img.RGBAAt(28, 102).G != 255 {
		t.Fatal("raster fill/tint", img.RGBAAt(30, 30), img.RGBAAt(30, 62), img.RGBAAt(28, 102))
	}
	if _, err := NewImageIcon(nil); err == nil {
		t.Fatal("accepted nil")
	}
}

func TestVisibleIcons(t *testing.T) {
	items := make([]CollectionItem, 50000)
	calls := 0
	var sel Selection
	widgetFrames(t, func(u *UI) {
		u.GridView("files", items, &sel, 220, CollectionOptions{Icon: func(CollectionItem) *Icon { calls++; return nil }})
	})
	if calls == 0 || calls > 50 {
		t.Fatal("visible icons", calls)
	}
}
