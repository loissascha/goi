package goi

import (
	"bytes"
	"image"
	"testing"
)

func TestGlyphPixelsStridedMask(t *testing.T) {
	mask := image.NewAlpha(image.Rect(-5, 3, 10, 12))
	for i := range mask.Pix {
		mask.Pix[i] = uint8(i * 7)
	}
	// Hide the concrete type to exercise the generic image.Image path.
	generic := struct{ image.Image }{mask}
	for _, origin := range []image.Point{{-3, 4}, {8, 10}} {
		got, want := make([]byte, 48), make([]byte, 48)
		fillGlyphPixels(got, mask, origin, 4, 3)
		fillGlyphPixels(want, generic, origin, 4, 3)
		if !bytes.Equal(got, want) {
			t.Fatalf("mask at %v: got %v, want %v", origin, got, want)
		}
	}
}
