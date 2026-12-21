package desktop

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestClipboardDIB(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 2))
	img.SetNRGBA(0, 0, color.NRGBA{255, 17, 13, 128})
	img.SetNRGBA(0, 1, color.NRGBA{1, 2, 3, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	dib := pngDIB(buf.Bytes())
	if len(dib) != 132 || !bytes.Equal(dib[124:], []byte{3, 2, 1, 255, 13, 17, 255, 128}) {
		t.Fatal("bad BGRA rows")
	}
	check := func(b []byte, want color.NRGBA) {
		t.Helper()
		data, err := dibPNG(b)
		if err != nil {
			t.Fatal(err)
		}
		out, err := png.Decode(bytes.NewReader(data))
		if err != nil || color.NRGBAModel.Convert(out.At(0, 0)) != want {
			t.Fatal(err, out)
		}
	}
	check(dib, img.NRGBAAt(0, 0))
	// A Windows Forms CF_BITMAP converted by Windows 10 to CF_DIBV5.
	v5 := append([]byte(nil), dib[:124]...)
	clear(v5[52:56])
	v5 = append(v5, dib[40:52]...)
	v5 = append(v5, dib[124:]...)
	check(v5, color.NRGBA{255, 17, 13, 255})
	for i := range len(dib) {
		if _, err := dibPNG(dib[:i]); err == nil {
			t.Fatal("accepted truncation", i)
		}
	}
	b := append(dib[:40:40], 3, 2, 1, 0, 6, 5, 4, 0)
	b[0], b[14], b[16] = 40, 24, 0
	binary.LittleEndian.PutUint32(b[8:], 0xfffffffe)
	check(b, color.NRGBA{1, 2, 3, 255})
	b[14] = 32
	check(b, color.NRGBA{1, 2, 3, 255})
	binary.LittleEndian.PutUint32(b[4:], 0x7fffffff)
	if _, err := dibPNG(b); err == nil {
		t.Fatal("accepted oversized bitmap")
	}
}
