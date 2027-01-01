package bundlecli

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
)

func makeIcon(src, stage, dest string) error {
	if strings.EqualFold(filepath.Ext(src), ".icns") {
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if len(data) < 8 || string(data[:4]) != "icns" {
			return fmt.Errorf("invalid ICNS file: %s", src)
		}
		return os.WriteFile(dest, data, 0644)
	}
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return fmt.Errorf("expected a square PNG or .icns: %w", err)
	}
	if img.Bounds().Dx() != img.Bounds().Dy() {
		return fmt.Errorf("icon must be square, got %v", img.Bounds().Size())
	}
	set := filepath.Join(stage, "AppIcon.iconset")
	if err := os.Mkdir(set, 0755); err != nil {
		return err
	}
	for _, size := range []int{16, 32, 128, 256, 512} {
		for i, suffix := range []string{"", "@2x"} {
			n := size * (i + 1)
			dst := image.NewNRGBA(image.Rect(0, 0, n, n))
			draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
			path := filepath.Join(set, fmt.Sprintf("icon_%dx%d%s.png", size, size, suffix))
			out, err := os.Create(path)
			if err != nil {
				return err
			}
			err = png.Encode(out, dst)
			closeErr := out.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
		}
	}
	return run("/usr/bin/iconutil", "-c", "icns", "-o", dest, set)
}
