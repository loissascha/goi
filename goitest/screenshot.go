// Package goitest provides screenshot assertions for Goi application tests.
package goitest

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Screenshot compares a headless frame with a reference PNG, pixel for pixel.
// On failure, run go test -artifacts to retain the actual frame and difference
// mask. Only pass update=true when deliberately replacing a reference.
func Screenshot(t testing.TB, path string, got *image.RGBA, update bool) {
	t.Helper()
	if got == nil || got.Bounds().Empty() {
		t.Fatal("empty screenshot")
	}
	if update {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := writePNG(path, got); err != nil {
			t.Fatal(err)
		}
		return
	}
	f, err := os.Open(path)
	var want image.Image
	if err == nil {
		want, err = png.Decode(f)
		f.Close()
	}
	var diff *image.RGBA
	if err == nil {
		diff, err = compare(want, got)
	}
	if err == nil {
		return
	}
	base := filepath.Join(t.ArtifactDir(), filepath.Base(path))
	if e := writePNG(base+".actual.png", got); e != nil {
		t.Error(e)
	}
	if diff != nil {
		if e := writePNG(base+".diff.png", diff); e != nil {
			t.Error(e)
		}
	}
	t.Errorf("screenshot %s: %v (use go test -artifacts to retain output)", path, err)
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func compare(want image.Image, got *image.RGBA) (*image.RGBA, error) {
	b := got.Bounds()
	if want.Bounds() != b {
		return nil, fmt.Errorf("got bounds %v, want %v", b, want.Bounds())
	}
	ref, ok := want.(*image.RGBA)
	if !ok {
		ref = image.NewRGBA(b)
		draw.Draw(ref, b, want, b.Min, draw.Src)
	}
	var mask *image.RGBA
	var changed image.Rectangle
	count := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if ref.RGBAAt(x, y) == got.RGBAAt(x, y) {
				continue
			}
			if mask == nil {
				mask = image.NewRGBA(b)
			}
			mask.SetRGBA(x, y, color.RGBA{R: 255, B: 128, A: 255})
			changed = changed.Union(image.Rect(x, y, x+1, y+1))
			count++
		}
	}
	if count != 0 {
		return mask, fmt.Errorf("changed pixels: %d within %v", count, changed)
	}
	return nil, nil
}
