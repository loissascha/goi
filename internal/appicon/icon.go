// Package appicon prepares square launcher artwork for Goi builders.
package appicon

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
)

var background = color.RGBA{22, 25, 32, 255}

// Load uses the development G when the application supplies no artwork.
func Load(path string) (image.Image, error) {
	return load(path, 4096)
}

// LoadWeb preserves the existing PWA builder's support for large square PNGs.
func LoadWeb(path string) (image.Image, error) {
	return load(path, 0)
}

func load(path string, limit int) (image.Image, error) {
	if path == "" {
		img := image.NewRGBA(image.Rect(0, 0, 32, 32))
		draw.Draw(img, img.Bounds(), image.NewUniform(background), image.Point{}, draw.Src)
		for _, r := range []image.Rectangle{image.Rect(6, 6, 26, 10), image.Rect(6, 10, 10, 26), image.Rect(10, 22, 26, 26), image.Rect(22, 15, 26, 22), image.Rect(16, 15, 22, 19)} {
			draw.Draw(img, r, image.NewUniform(color.RGBA{105, 203, 183, 255}), image.Point{}, draw.Src)
		}
		return img, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		return nil, fmt.Errorf("-icon %q: expected a square PNG: %w", path, err)
	}
	if cfg.Width != cfg.Height {
		return nil, fmt.Errorf("-icon %q: expected a square PNG, got %dx%d", path, cfg.Width, cfg.Height)
	}
	if limit > 0 && cfg.Width > limit {
		return nil, fmt.Errorf("-icon %q: maximum size is %dx%d", path, limit, limit)
	}
	if _, err = f.Seek(0, 0); err != nil {
		return nil, err
	}
	return png.Decode(f)
}

// Write scales the entire image. Apple requires opaque app icons.
func Write(path string, src image.Image, size int, opaque bool) error {
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	if opaque {
		draw.Draw(dst, dst.Bounds(), image.NewUniform(background), image.Point{}, draw.Src)
	}
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err = png.Encode(f, dst); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
