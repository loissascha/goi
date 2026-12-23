package goi

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"testing"
	"testing/iotest"
)

func TestReadImageNRGBA(t *testing.T) {
	p := image.NewNRGBA(image.Rect(0, 0, 13, 9))
	for i := 0; i < len(p.Pix); i += 4 {
		p.Pix[i], p.Pix[i+1], p.Pix[i+2], p.Pix[i+3] = byte(i), 15, 60, 255
	}
	for _, format := range []string{"jpeg", "png", "gif"} {
		var data bytes.Buffer
		var err error
		switch format {
		case "jpeg":
			err = jpeg.Encode(&data, p, nil)
		case "png":
			p.SetNRGBA(3, 5, color.NRGBA{255, 0, 0, 128})
			err = png.Encode(&data, p)
		case "gif":
			err = gif.Encode(&data, p, nil)
		}
		if err != nil {
			t.Fatal(err)
		}
		want, err := DecodeImage(data.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		got, err := ReadImageNRGBA(iotest.OneByteReader(&data))
		if err != nil || got.Bounds() != want.Bounds() {
			t.Fatalf("%s: wrong size or error: %v", format, err)
		}
		for y := range p.Rect.Dy() {
			for x := range p.Rect.Dx() {
				c := color.NRGBAModel.Convert(want.At(x, y)).(color.NRGBA)
				if got.NRGBAAt(x, y) != c {
					t.Fatalf("%s: pixel %d,%d = %v, want %v", format, x, y, got.NRGBAAt(x, y), c)
				}
			}
		}
	}
}

func TestReadImageNRGBAErrors(t *testing.T) {
	if _, err := ReadImageNRGBA(iotest.ErrReader(io.ErrUnexpectedEOF)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("lost read error", err)
	}
	// A valid GIF header with a 65535x65535 logical screen and no frame.
	header := []byte("GIF89a\xff\xff\xff\xff\x00\x00\x00")
	if _, _, err := image.DecodeConfig(bytes.NewReader(header)); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{nil, []byte("bad"), header} {
		if img, err := ReadImageNRGBA(bytes.NewReader(data)); img != nil || err == nil {
			t.Fatal("accepted invalid image")
		}
	}
}
