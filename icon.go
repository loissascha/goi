package goi

import (
	"bytes"
	"fmt"
	"image"
	"math"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

// Icon is a reusable monochrome SVG. Create it once outside the frame callback.
type Icon struct {
	svg *oksvg.SvgIcon
}

// NewSVGIcon parses a simple SVG with a positive viewBox or dimensions.
// Fills and strokes (including currentColor) contribute opacity, not color.
func NewSVGIcon(data []byte) (*Icon, error) {
	s, err := oksvg.ReadReplacingCurrentColor(bytes.NewReader(data), "#ffffff")
	if err != nil {
		return nil, fmt.Errorf("goi: parse SVG icon: %w", err)
	}
	if !(s.ViewBox.W > 0 && s.ViewBox.H > 0) || len(s.SVGPaths) == 0 {
		return nil, fmt.Errorf("goi: SVG icon needs positive dimensions and drawable shapes")
	}
	return &Icon{svg: s}, nil
}

type iconKey struct {
	icon *Icon
	size int
}

func (i *Icon) mask(size int) []byte {
	s := *i.svg // SetTarget changes the transform; keep the original reusable.
	n := float64(size)
	scale := n / max(s.ViewBox.W, s.ViewBox.H)
	w, h := s.ViewBox.W*scale, s.ViewBox.H*scale
	s.SetTarget((n-w)/2, (n-h)/2, w, h)
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	scanner := rasterx.NewScannerGV(size, size, img, img.Bounds())
	s.Draw(rasterx.NewDasher(size, size, scanner), 1)
	for j := 0; j < len(img.Pix); j += 4 {
		img.Pix[j], img.Pix[j+1], img.Pix[j+2] = 255, 255, 255
	}
	return img.Pix
}

// DrawIcon fits an icon into window-relative bounds using the current canvas
// clip. It does not advance layout. Use inside Canvas or InteractiveCanvas.
func (u *UI) DrawIcon(icon *Icon, b Rect, tint Color) error {
	if !u.canDraw() || icon == nil || icon.svg == nil || b.W <= 0 || b.H <= 0 {
		return nil
	}
	side := min(b.W, b.H)
	dst := Rect{X: b.X + (b.W-side)/2, Y: b.Y + (b.H-side)/2, W: side, H: side}
	// Bound large masks and bucket larger sizes to conserve shared atlas space.
	size := max(1, int(math.Round(float64(min(side*u.scale, 128)))))
	if size > 32 {
		size = (size + 7) &^ 7
	}
	key := iconKey{icon, size}
	t := u.font.icons[key]
	if t == nil {
		var err error
		t, err = newGlyphTexture(u.r, size, size, icon.mask(size))
		if err != nil {
			return err
		}
		if u.font.icons == nil {
			u.font.icons = make(map[iconKey]*Texture)
		}
		u.font.icons[key] = t
	}
	return drawMask(u.r, t, dst, tint)
}

// Icon draws a left-aligned icon in Theme.Text. Size is in logical units.
func (u *UI) Icon(icon *Icon, size float32) {
	b := u.next(max(0, size))
	b.W = min(b.W, size)
	u.drawIcon(icon, b)
}

func (u *UI) drawIcon(icon *Icon, b Rect) {
	tint := u.Theme.Text
	u.canvas(b, func(_ *Renderer, b Rect) error {
		return u.DrawIcon(icon, b, tint)
	})
}

func (u *UI) iconLabel(b Rect, icon *Icon, text string) {
	if icon != nil && icon.svg != nil {
		size := min(u.Theme.FontSize, b.H, b.W)
		u.drawIcon(icon, Rect{X: b.X, Y: b.Y, W: size, H: b.H})
		b.X += size + u.Theme.Gap
		b.W -= size + u.Theme.Gap
	}
	u.label(b, text, u.Theme.Text, 0)
}

// IconLabel draws an icon before the label at Theme.FontSize.
func (u *UI) IconLabel(icon *Icon, text string) {
	u.iconLabel(u.next(u.Theme.Height), icon, text)
}

// IconButton behaves like Button. An empty label centers the icon.
func (u *UI) IconButton(id string, icon *Icon, label string) bool {
	b := u.next(u.Theme.Height)
	events := u.control(id, b, false)
	if label == "" && icon != nil {
		size := min(u.Theme.FontSize, b.W, b.H)
		u.drawIcon(icon, inset(b, (b.W-size)/2))
	} else {
		u.iconLabel(inset(b, 12), icon, label)
	}
	return activated(events)
}
