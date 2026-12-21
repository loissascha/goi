package desktop

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
)

var errDIB = errors.New("invalid or unsupported clipboard bitmap")

// Packed DIBs have no BMP file header. Support uncompressed BGR/BGRX
// and the standard BGRA bitfields. BI_RGB's unused fourth byte is opaque.
func dibPNG(b []byte) ([]byte, error) {
	if len(b) < 40 || len(b) > clipboardLimit {
		return nil, errDIB
	}
	le := binary.LittleEndian
	header := int(le.Uint32(b))
	if header != 40 && header != 108 && header != 124 || header > len(b) {
		return nil, errDIB
	}
	w, h := int(int32(le.Uint32(b[4:]))), int(int32(le.Uint32(b[8:])))
	top := h < 0
	if top {
		h = -h
	}
	if !validClipboardSize(w, h) || le.Uint16(b[12:]) != 1 || le.Uint32(b[32:]) != 0 {
		return nil, errDIB
	}
	bits, compression := le.Uint16(b[14:]), le.Uint32(b[16:])
	if bits != 24 && bits != 32 {
		return nil, errDIB
	}
	offset, alpha := header, false
	if compression == 3 && bits == 32 {
		if header == 40 {
			offset += 12
		}
		if len(b) < offset || le.Uint32(b[40:]) != 0xff0000 || le.Uint32(b[44:]) != 0xff00 || le.Uint32(b[48:]) != 0xff {
			return nil, errDIB
		}
		if header >= 108 {
			mask := le.Uint32(b[52:])
			if mask != 0 && mask != 0xff000000 {
				return nil, errDIB
			}
			alpha = mask != 0
		}
	} else if compression != 0 {
		return nil, errDIB
	}
	if header == 124 && le.Uint32(b[116:]) != 0 {
		return nil, errDIB
	}
	step := int(bits / 8)
	stride := (w*step + 3) &^ 3
	if h > (len(b)-offset)/stride {
		return nil, errDIB
	}
	// Windows 10 can synthesize CF_DIBV5 from CF_BITMAP with an extra
	// copy of the three BI_BITFIELDS masks following the V5 header. Require
	// the exact extra length as well as the masks: real pixels may match.
	if header == 124 && compression == 3 && !alpha && len(b)-offset-h*stride == 12 &&
		int(le.Uint32(b[20:])) == h*stride && bytes.Equal(b[offset:offset+12], b[40:52]) {
		offset += 12
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		row := y
		if !top {
			row = h - 1 - y
		}
		src, dst := b[offset+row*stride:], img.Pix[y*img.Stride:]
		for x := range w {
			i, j := x*step, x*4
			dst[j], dst[j+1], dst[j+2], dst[j+3] = src[i+2], src[i+1], src[i], 255
			if alpha {
				dst[j+3] = src[i+3]
			}
		}
	}
	var out clipboardBuffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func pngDIB(b []byte) []byte {
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || !validClipboardSize(cfg.Width, cfg.Height) || cfg.Width*cfg.Height > (clipboardLimit-124)/4 {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	w, h := cfg.Width, cfg.Height
	out := make([]byte, 124+4*w*h)
	for i, v := range []uint32{124, uint32(w), uint32(h), 32<<16 | 1, 3, uint32(len(out) - 124), 0, 0, 0, 0, 0xff0000, 0xff00, 0xff, 0xff000000, 0x73524742} {
		binary.LittleEndian.PutUint32(out[i*4:], v)
	}
	binary.LittleEndian.PutUint32(out[108:], 4) // LCS_GM_IMAGES
	for y := range h {
		for x := range w {
			i := 124 + 4*((h-1-y)*w+x)
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			out[i], out[i+1], out[i+2], out[i+3] = c.B, c.G, c.R, c.A
		}
	}
	return out
}
