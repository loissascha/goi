package desktop

import (
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"testing"
	"time"
)

func TestClipboardCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ReadImage(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := WriteText(ctx, "x"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestClipboardLive(t *testing.T) {
	if os.Getenv("GOI_CLIPBOARD_LIVE") != "1" {
		t.Skip("requires a disposable desktop clipboard")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(1, 1, color.NRGBA{255, 40, 9, 128})
	if err := WriteImage(ctx, img); err != nil {
		t.Fatal(err)
	}
	got, err := ReadImage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds() != img.Bounds() {
		t.Fatal(got.Bounds())
	}
	for y := range 2 {
		for x := range 2 {
			if color.NRGBAModel.Convert(got.At(x, y)) != img.NRGBAAt(x, y) {
				t.Fatal(x, y, got.At(x, y))
			}
		}
	}
	const text = "λ canvas\n"
	if err := WriteText(ctx, text); err != nil {
		t.Fatal(err)
	}
	if v, err := ReadText(ctx); err != nil || v != text {
		t.Fatal(v, err)
	}
}

func TestFileFilters(t *testing.T) {
	for _, ext := range []string{"", "*.png", "png;*", "p/ng", ".jpg"} {
		o := FileDialog{Filters: []FileFilter{{"Images", []string{ext}}}}
		if o.validate() == nil {
			t.Fatal(ext)
		}
	}
	if err := (FileDialog{Filters: []FileFilter{{"Images", []string{"png", "jpg"}}}}).validate(); err != nil {
		t.Fatal(err)
	}
}
