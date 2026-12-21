package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// TV launchers display the banner by itself, without the application label.
func tvBanner(dir, name string) error {
	f, err := opentype.Parse(gobold.TTF)
	if err != nil {
		return err
	}
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{22, 25, 32, 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 166, 320, 180), image.NewUniform(color.RGBA{93, 207, 187, 255}), image.Point{}, draw.Src)
	for size := 36; size >= 12; size -= 2 {
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(size), DPI: 72})
		if err != nil {
			return err
		}
		d := font.Drawer{Dst: img, Src: image.White, Face: face}
		w := d.MeasureString(name).Ceil()
		if w <= 292 || size == 12 {
			d.Dot = fixed.P(max(14, (320-w)/2), 83+size/3)
			d.DrawString(name)
			face.Close()
			break
		}
		face.Close()
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.Create(filepath.Join(dir, "goi_banner.png"))
	if err != nil {
		return err
	}
	if err := png.Encode(file, img); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}
