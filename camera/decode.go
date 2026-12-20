package camera

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"io"
	"sync"
)

// Some UVC cameras omit the standard Huffman tables from MJPEG frames.
// Extract the encoder's standard color tables once. Insert them after SOI
// so any tables explicitly provided by the camera still take precedence.
var standardDHT = sync.OnceValue(func() []byte {
	var buf bytes.Buffer
	if jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1)), nil) != nil {
		return nil
	}
	data := buf.Bytes()
	var tables []byte
	for pos := 2; pos+4 <= len(data) && data[pos] == 0xff && data[pos+1] != 0xda; {
		end := pos + 2 + int(binary.BigEndian.Uint16(data[pos+2:]))
		if end > len(data) || end < pos+4 {
			return nil
		}
		if data[pos+1] == 0xc4 {
			tables = append(tables, data[pos:end]...)
		}
		pos = end
	}
	return tables
})

func decodeJPEG(dst *image.NRGBA, data []byte, w, h int) (*image.NRGBA, error) {
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if config.Width != w || config.Height != h || !validSize(w, h) {
		return nil, errors.New("camera: unexpected JPEG dimensions")
	}
	var reader io.Reader = bytes.NewReader(data)
	if !bytes.Contains(data, []byte{0xff, 0xc4}) {
		reader = io.MultiReader(bytes.NewReader(data[:2]), bytes.NewReader(standardDHT()), bytes.NewReader(data[2:]))
	}
	src, err := jpeg.Decode(reader)
	if err != nil {
		return nil, err
	}
	dst = pixels(dst, w, h)
	// JPEG is opaque, so RGBA and NRGBA bytes match. This enables the
	// standard library's optimized YCbCr-to-RGBA conversion.
	draw.Draw((*image.RGBA)(dst), dst.Bounds(), src, image.Point{}, draw.Src)
	return dst, nil
}

func clip(v int) byte { return byte(max(0, min(255, (v+128)>>8))) }

// Packed Y0 U Y1 V, limited-range BT.601. Drivers may pad each row.
func decodeYUYV(dst *image.NRGBA, data []byte, w, h, stride int) (*image.NRGBA, error) {
	if !validSize(w, h) || w%2 != 0 || stride < 2*w || len(data) < 2*w || (len(data)-2*w)/stride < h-1 {
		return nil, errors.New("camera: invalid YUYV frame")
	}
	dst = pixels(dst, w, h)
	for y := 0; y < h; y++ {
		row := data[y*stride : y*stride+2*w]
		out := dst.Pix[y*dst.Stride:][:w*4]
		for x := 0; x < len(row); x += 4 {
			u, v := int(row[x+1])-128, int(row[x+3])-128
			for j := 0; j < 4; j += 2 {
				l := 298 * (int(row[x+j]) - 16)
				i := (x + j) * 2
				out[i], out[i+1], out[i+2], out[i+3] = clip(l+409*v), clip(l-100*u-208*v), clip(l+516*u), 255
			}
		}
	}
	return dst, nil
}
