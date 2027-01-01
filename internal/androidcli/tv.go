package androidcli

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// TV launchers display the banner by itself, without the application label.
func tvBanner(dir, name, banner string) error {
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	if banner != "" {
		if err := loadBanner(img, banner); err != nil {
			return fmt.Errorf("-tv-banner %q: %w", banner, err)
		}
	} else if err := drawDebugBanner(img, name); err != nil {
		return err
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

func loadBanner(dst *image.RGBA, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		return err
	}
	if cfg.Width > 4096 || cfg.Height > 2304 || cfg.Width*9 != cfg.Height*16 {
		return fmt.Errorf("expected a 16:9 PNG up to 4096×2304, got %d×%d", cfg.Width, cfg.Height)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	src, err := png.Decode(f)
	if err != nil {
		return err
	}
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return nil
}

func drawDebugBanner(img *image.RGBA, name string) error {
	f, err := opentype.Parse(gobold.TTF)
	if err != nil {
		return err
	}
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
	return nil
}
