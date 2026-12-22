package goi

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestSVGGradientAndStroke(t *testing.T) {
	icon, err := NewSVGIcon([]byte(`<svg viewBox="0 0 100 20">
<defs><linearGradient id="g"><stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/></linearGradient></defs>
<rect width="100" height="20" fill="url(#g)"/>
<path d="M0 10 H100" stroke-width="4" stroke="currentColor"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	img, err := rasterSVG(icon, image.Rect(0, 0, 100, 20), Color{G: 255, A: 255})
	if err != nil {
		t.Fatal(err)
	}
	if img.RGBAAt(5, 5).R < 220 || img.RGBAAt(95, 5).B < 220 || img.RGBAAt(50, 10).G < 240 {
		t.Fatal("expected red to blue gradient with green stroke", img.RGBAAt(5, 5), img.RGBAAt(95, 5), img.RGBAAt(50, 10))
	}
}

func TestImageLoaders(t *testing.T) {
	const path = "examples/images/logo.svg"
	if _, err := LoadSVGIcon(path); err != nil {
		t.Fatal(err)
	}
	logo, err := LoadSVGImage(path)
	if err != nil {
		t.Fatal(err)
	}
	if logo.Bounds().Size() != image.Pt(120, 60) || logo.At(87, 21) != (color.RGBA{255, 188, 69, 255}) {
		t.Fatal("unexpected logo raster")
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, logo); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "logo.png")
	if err := os.WriteFile(file, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	img, err := LoadImage(file)
	if err != nil || img.Bounds() != logo.Bounds() {
		t.Fatal("LoadImage", err)
	}
	img, err = DecodeImage(buf.Bytes())
	if err != nil || img.Bounds() != logo.Bounds() {
		t.Fatal("DecodeImage", err)
	}
	if _, err := DecodeImage(nil); err == nil {
		t.Fatal("decoded empty image")
	}
}

func TestSVGIconMask(t *testing.T) {
	icon, err := NewSVGIcon([]byte(`<svg viewBox="1 2 20 10"><rect x="1" y="2" width="20" height="10" fill="currentColor"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{20, 40} {
		mask := icon.mask(size)
		for y := range size {
			want := byte(0)
			if y >= size/4 && y < 3*size/4 {
				want = 255
			}
			if got := mask[4*(y*size+size/2)+3]; got != want {
				t.Fatalf("size %d row %d: alpha %d, want %d", size, y, got, want)
			}
		}
	}
}

func TestSVGIconInvalid(t *testing.T) {
	for _, data := range []string{"<svg", `<svg viewBox="0 0 24 24"/>`, `<svg><circle r="1"/></svg>`} {
		if _, err := NewSVGIcon([]byte(data)); err == nil {
			t.Errorf("accepted %q", data)
		}
	}
}
