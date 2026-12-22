package goi

import (
	"bytes"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"sync"

	"github.com/srwiley/rasterx"
)

// LoadSVGIcon reads a reusable widget icon before the frame loop.
func LoadSVGIcon(path string) (*Icon, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return NewSVGIcon(data)
}

// LoadImage reads a raster image in a registered format (including PNG, JPEG and GIF).
func LoadImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}

// DecodeImage decodes raster image bytes. For SVGs use NewSVGImage.
func DecodeImage(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

// SVGImage is an immutable, full-color SVG. Image widgets rasterize it at
// display scale. Standard image.Image consumers see a viewBox-sized raster.
type SVGImage struct {
	icon   *Icon
	bounds image.Rectangle
	pixels func() *image.RGBA
}

// LoadSVGImage reads a scalable illustration or logo from a file.
func LoadSVGImage(path string) (*SVGImage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return NewSVGImage(data)
}

// NewSVGImage parses SVG bytes, using black for currentColor.
func NewSVGImage(data []byte) (*SVGImage, error) {
	i, err := NewSVGIcon(data)
	if err != nil {
		return nil, err
	}
	v := i.svg.ViewBox
	b := svgBounds(v.W, v.H)
	return &SVGImage{icon: i, bounds: b, pixels: sync.OnceValue(func() *image.RGBA {
		img, _ := rasterSVG(i, b, Color{A: 255})
		return img
	})}, nil
}

func (s *SVGImage) Bounds() image.Rectangle { return s.bounds }
func (s *SVGImage) ColorModel() color.Model { return color.RGBAModel }
func (s *SVGImage) At(x, y int) color.Color { return s.pixels().At(x, y) }

// Limit allocations for large viewBoxes and highly cropped cover images.
func svgBounds(w, h float64) image.Rectangle {
	scale := min(1, 4096/max(w, h))
	return image.Rect(0, 0, max(1, int(math.Round(w*scale))), max(1, int(math.Round(h*scale))))
}

type svgKey struct {
	icon   *Icon
	bounds image.Rectangle
	tint   Color
}

func rasterSVG(icon *Icon, b image.Rectangle, tint Color) (*image.RGBA, error) {
	s, err := icon.colored(tint)
	if err != nil {
		return nil, err
	}
	img := image.NewRGBA(b)
	w, h := b.Dx(), b.Dy()
	s.SetTarget(0, 0, float64(w), float64(h))
	scanner := rasterx.NewScannerGV(w, h, img, b)
	s.Draw(rasterx.NewDasher(w, h, scanner), 1)
	return img, nil
}

func (u *UI) svgPixels(icon *Icon, w, h float32, tint Color) (*image.RGBA, error) {
	b := svgBounds(float64(w*u.Scale()), float64(h*u.Scale()))
	key := svgKey{icon, b, tint}
	if img := u.font.svgs[key]; img != nil {
		return img, nil
	}
	img, err := rasterSVG(icon, b, tint)
	if err != nil {
		return nil, err
	}
	if u.font.svgs == nil {
		u.font.svgs = make(map[svgKey]*image.RGBA)
	}
	u.font.svgs[key] = img
	return img, nil
}
