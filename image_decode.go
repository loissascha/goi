package goi

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"io"
)

// ReadImageNRGBA decodes a display image into straight-alpha pixels for reuse
// with Image. Call it from a background goroutine, never from a frame or
// JavaScript callback: on the web it can wait for a browser worker.
//
// The encoded input is limited to 16 MiB and the decoded size to 16 megapixels
// (16 << 20). Browser JPEG and PNG decoding can differ in color, orientation
// and transparent pixels. Use DecodeImage for Go's original decoder semantics.
func ReadImageNRGBA(r io.Reader) (*image.NRGBA, error) {
	const maxBytes = 16 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, errors.New("goi: encoded image exceeds 16 MiB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > (16<<20)/cfg.Height {
		return nil, errors.New("goi: invalid image size or more than 16 megapixels")
	}
	if format == "jpeg" || format == "png" {
		if img := browserImage(data, cfg); img != nil {
			return img, nil
		}
	}
	src, err := DecodeImage(data)
	if err != nil {
		return nil, err
	}
	return straightPixels(src), nil
}

func straightPixels(src image.Image) *image.NRGBA {
	if n, ok := src.(*image.NRGBA); ok {
		return n
	}
	dst := image.NewNRGBA(src.Bounds())
	switch src.(type) {
	case *image.YCbCr, *image.Gray:
		// Opaque pixels have identical RGBA and NRGBA bytes. Use the
		// optimized YCbCr conversion in image/draw.
		rgba := &image.RGBA{Pix: dst.Pix, Stride: dst.Stride, Rect: dst.Rect}
		draw.Draw(rgba, dst.Rect, src, dst.Rect.Min, draw.Src)
	default:
		draw.Draw(dst, dst.Rect, src, dst.Rect.Min, draw.Src)
	}
	return dst
}
