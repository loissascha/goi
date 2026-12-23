// Package benchmarks provides deterministic inputs for native and browser runs.
package benchmarks

import "image"

func Poster(id int) *image.NRGBA {
	p := image.NewNRGBA(image.Rect(0, 0, 342, 513))
	for i := 0; i < len(p.Pix); i += 4 {
		p.Pix[i] = byte(id*27 + i/p.Stride)
		p.Pix[i+1] = byte(i / 4)
		p.Pix[i+2] = byte(i / 700)
		p.Pix[i+3] = 255
	}
	return p
}
