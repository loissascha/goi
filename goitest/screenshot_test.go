package goitest

import (
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestScreenshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "testdata", "sample.png")
	img := image.NewRGBA(image.Rect(0, 0, 10, 8))
	img.SetRGBA(0, 0, color.RGBA{G: 249, A: 255})
	Screenshot(t, path, img, true)
	Screenshot(t, path, img, false)
	other := image.NewRGBA(img.Bounds())
	mask, err := compare(img, other)
	if err == nil || !strings.Contains(err.Error(), "pixels: 1 ") || mask.RGBAAt(0, 0).A != 255 || mask.RGBAAt(1, 1).A != 0 {
		t.Fatal(err)
	}
	if _, err := compare(img, image.NewRGBA(image.Rect(0, 0, 8, 10))); err == nil {
		t.Fatal("size mismatch")
	}
}
