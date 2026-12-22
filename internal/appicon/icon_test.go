package appicon

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestIcons(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "launcher art.png")
	if _, err := Load(path); err == nil {
		t.Fatal("missing icon accepted")
	}
	if err := os.WriteFile(path, []byte("not png"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("invalid icon accepted")
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 2, 1))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("non-square icon accepted")
	}
	art := image.NewRGBA(image.Rect(0, 0, 32, 32))
	art.SetRGBA(16, 16, color.RGBA{R: 255, A: 255})
	for _, opaque := range []bool{false, true} {
		if err := Write(path, art, 32, opaque); err != nil {
			t.Fatal(err)
		}
		img, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		_, _, _, a := img.At(0, 0).RGBA()
		r, g, b, _ := img.At(16, 16).RGBA()
		if (a == 65535) != opaque || r != 65535 || g != 0 || b != 0 {
			t.Fatal(opaque, a, r, g, b)
		}
	}
}
