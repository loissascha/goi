package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/image/draw"
)

func defaultIcon() image.Image {
	m := image.NewRGBA(image.Rect(0, 0, 256, 256))
	for y := range 256 {
		for x := range 256 {
			dx, dy := x-128, y-128
			if dx*dx+dy*dy < 124*124 {
				c := color.RGBA{R: 24, G: 38, B: 57, A: 255}
				if dx*dx+dy*dy < 84*84 && dx*dx+dy*dy > 55*55 && !(dx > 0 && dy < 0 && dy > -40) || dx >= 0 && dx < 75 && dy >= 0 && dy < 26 {
					c = color.RGBA{R: 75, G: 222, B: 199, A: 255}
				}
				m.SetRGBA(x, y, c)
			}
		}
	}
	return m
}
func (p project) icon() (image.Image, error) {
	if p.Icon == "" {
		return defaultIcon(), nil
	}
	f, err := os.Open(p.Icon)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil || cfg.Width != cfg.Height || cfg.Width > 4096 {
		return nil, fmt.Errorf("icon must be a square PNG up to 4096 pixels")
	}
	if _, err = f.Seek(0, 0); err != nil {
		return nil, err
	}
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	if cfg.Width == 256 {
		return img, nil
	}
	out := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	draw.CatmullRom.Scale(out, out.Bounds(), img, img.Bounds(), draw.Src, nil)
	return out, nil
}
func writeIcon(path string, img image.Image) error {
	return output(path, 0644, func(f *os.File) error { return png.Encode(f, img) })
}

// Publish only complete artifacts. Never follow a symlink at the final name.
func output(path string, mode fs.FileMode, write func(*os.File) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".goi-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = write(f)
	if err == nil {
		err = f.Chmod(mode)
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func put(path, text string, mode fs.FileMode) error {
	return output(path, mode, func(f *os.File) error { _, err := io.WriteString(f, text); return err })
}
func stream(dst io.Writer, src string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("expected a regular file: %s", src)
	}
	_, err = io.Copy(dst, f)
	return err
}
func copyFile(dst, src string, mode fs.FileMode) error {
	return output(dst, mode, func(f *os.File) error { return stream(f, src) })
}
func archive(dst, root string) error {
	return output(dst, 0644, func(f *os.File) error {
		if strings.HasSuffix(dst, ".zip") {
			z := zip.NewWriter(f)
			if err := z.AddFS(os.DirFS(root)); err != nil {
				return err
			}
			return z.Close()
		}
		gz, err := gzip.NewWriterLevel(f, gzip.BestSpeed)
		if err != nil {
			return err
		}
		tw := tar.NewWriter(gz)
		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || path == root {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if !info.IsDir() && !info.Mode().IsRegular() {
				return fmt.Errorf("unexpected file in stage: %s", path)
			}
			h, err := tar.FileInfoHeader(info, "")
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			h.Name = filepath.ToSlash(rel)
			// Windows filesystems do not retain Unix mode bits. Restore
			// the installation tree's modes for cross-built tar and DEB.
			h.Mode = 0644
			if info.IsDir() || strings.HasPrefix(h.Name, "usr/bin/") || strings.HasPrefix(h.Name, "bin/") {
				h.Mode = 0755
			}
			h.Uid = 0
			h.Gid = 0
			h.Uname = "root"
			h.Gname = "root"
			h.ModTime = time.Unix(0, 0)
			h.AccessTime = time.Time{}
			h.ChangeTime = time.Time{}
			if err = tw.WriteHeader(h); err != nil || info.IsDir() {
				return err
			}
			return stream(tw, path)
		})
		if err != nil {
			return err
		}
		if err = tw.Close(); err != nil {
			return err
		}
		return gz.Close()
	})
}
