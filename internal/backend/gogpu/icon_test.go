//go:build !sdl3 && (gogpu || (!linux && !darwin && (!windows || !goiwin32)) || android || ios)

package gogpu

import (
	"image"
	"image/color"
	"runtime"
	"testing"
)

func TestNativeIconFitsX11Request(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("X11 only")
	}
	src := image.NewRGBA(image.Rect(20, 30, 276, 286))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	got := nativeIcon(src)
	b := got.Bounds()
	if 8+b.Dx()*b.Dy() > 65535 || b.Empty() || b.Dx() != b.Dy() {
		t.Fatalf("invalid X11 icon bounds: %v", b)
	}
	if got.At(b.Min.X, b.Min.Y) != (color.RGBA{255, 255, 255, 255}) {
		t.Fatal("lost the image origin while scaling")
	}
}
