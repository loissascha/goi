package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
)

//go:embed sw.js
var worker []byte

func packagePWA(out, name, icon string) error {
	var src image.Image
	if icon != "" {
		f, err := os.Open(icon)
		if err != nil {
			return err
		}
		defer f.Close()
		src, err = png.Decode(f)
		if err != nil {
			return err
		}
		if src.Bounds().Dx() != src.Bounds().Dy() {
			return fmt.Errorf("expected a square PNG")
		}
	} else {
		// A simple G for development builds.
		img := image.NewRGBA(image.Rect(0, 0, 32, 32))
		draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{22, 25, 32, 255}), image.Point{}, draw.Src)
		for _, r := range []image.Rectangle{image.Rect(6, 6, 26, 10), image.Rect(6, 10, 10, 26), image.Rect(10, 22, 26, 26), image.Rect(22, 15, 26, 22), image.Rect(16, 15, 22, 19)} {
			draw.Draw(img, r, image.NewUniform(color.RGBA{105, 203, 183, 255}), image.Point{}, draw.Src)
		}
		src = img
	}
	var icons []map[string]string
	files := []string{"index.html", "wasm_exec.js", "app.wasm", "app.webmanifest"}
	for _, n := range []int{192, 512} {
		target := image.NewRGBA(image.Rect(0, 0, n, n))
		draw.CatmullRom.Scale(target, target.Bounds(), src, src.Bounds(), draw.Src, nil)
		var buf bytes.Buffer
		if err := png.Encode(&buf, target); err != nil {
			return err
		}
		filename := fmt.Sprintf("icon-%d.png", n)
		if err := os.WriteFile(filepath.Join(out, filename), buf.Bytes(), 0644); err != nil {
			return err
		}
		files = append(files, filename)
		icons = append(icons, map[string]string{"src": filename, "sizes": fmt.Sprintf("%dx%d", n, n), "type": "image/png"})
	}
	manifest, err := json.Marshal(map[string]any{"name": name, "short_name": name, "start_url": "./", "scope": "./", "display": "standalone", "theme_color": "#161920", "background_color": "#161920", "icons": icons})
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(out, "app.webmanifest"), manifest, 0644); err != nil {
		return err
	}
	h := sha256.New()
	h.Write(worker)
	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(out, file))
		if err != nil {
			return err
		}
		h.Write(data)
	}
	script := bytes.Replace(worker, []byte("BUILD_VERSION"), []byte(fmt.Sprintf("%x", h.Sum(nil))), 1)
	return os.WriteFile(filepath.Join(out, "sw.js"), script, 0644)
}
