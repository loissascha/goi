package goi

import (
	"encoding/hex"
	"errors"
	"math"
	"strings"
)

// Hex returns uppercase #RRGGBB for opaque colors, #RRGGBBAA otherwise.
func Hex(c Color) string {
	s := hexRGBA(c)
	if c.A == 255 {
		return s[:7]
	}
	return s
}

func hexRGBA(c Color) string {
	const digits = "0123456789ABCDEF"
	var b [9]byte
	b[0] = '#'
	for i, v := range [...]byte{c.R, c.G, c.B, c.A} {
		b[1+i*2], b[2+i*2] = digits[v>>4], digits[v&15]
	}
	return string(b[:])
}

// ParseHex accepts RGB, RGBA, RRGGBB and RRGGBBAA, optionally prefixed
// with #. Missing alpha defaults to opaque.
func ParseHex(text string) (Color, error) {
	c, _, err := parseHex(text)
	return c, err
}

func parseHex(text string) (Color, bool, error) {
	s := strings.TrimPrefix(strings.TrimSpace(text), "#")
	var b [8]byte
	if len(s) == 3 || len(s) == 4 {
		for i := 0; i < len(s); i++ {
			b[i*2], b[i*2+1] = s[i], s[i]
		}
		s = string(b[:len(s)*2])
	}
	if len(s) != 6 && len(s) != 8 {
		return Color{}, false, errors.New("goi: expected 3, 4, 6 or 8 hex digits")
	}
	data := [4]byte{0, 0, 0, 255}
	if _, err := hex.Decode(data[:], []byte(s)); err != nil {
		return Color{}, false, err
	}
	return Color{R: data[0], G: data[1], B: data[2], A: data[3]}, len(s) == 8, nil
}

func hueDegrees(h float32) float32 {
	if math.IsNaN(float64(h)) || math.IsInf(float64(h), 0) {
		return 0
	}
	h = float32(math.Mod(float64(h), 360))
	if h < 0 {
		h += 360
	}
	return h
}

func colorUnit(v float32) float32 {
	if !(v > 0) {
		return 0
	}
	return min(v, 1)
}
func colorByte(v float32) byte { return byte(colorUnit(v)*255 + .5) }

// HSV creates an opaque color. Hue wraps in degrees; saturation and value
// are clamped to [0,1].
func HSV(h, s, v float32) Color {
	h = hueDegrees(h) / 60
	s, v = colorUnit(s), colorUnit(v)
	channel := func(n float32) byte {
		k := h + n
		if k >= 6 {
			k -= 6
		}
		return colorByte(v * (1 - s*colorUnit(min(k, 4-k))))
	}
	return Color{R: channel(5), G: channel(3), B: channel(1), A: 255}
}

// HSL creates an opaque color from degrees and saturation/lightness in [0,1].
func HSL(h, s, l float32) Color {
	l = colorUnit(l)
	v := l + colorUnit(s)*min(l, 1-l)
	if v == 0 {
		return Color{A: 255}
	}
	return HSV(h, 2*(1-l/v), v)
}

// RGBToHSV ignores alpha. Hue is in degrees (zero for grays); S and V
// are in [0,1].
func RGBToHSV(c Color) (h, s, v float32) {
	r, g, b := float32(c.R), float32(c.G), float32(c.B)
	top := max(r, g, b)
	d := top - min(r, g, b)
	v = top / 255
	if d == 0 {
		return 0, 0, v
	}
	switch top {
	case r:
		h = (g - b) / d
	case g:
		h = 2 + (b-r)/d
	default:
		h = 4 + (r-g)/d
	}
	return hueDegrees(60 * h), d / top, v
}

// RGBToHSL ignores alpha. Hue is in degrees (zero for grays); S and L
// are in [0,1].
func RGBToHSL(c Color) (h, s, l float32) {
	h, s, v := RGBToHSV(c)
	l = v * (1 - s/2)
	if l == 0 || l == 1 {
		return h, 0, l
	}
	return h, (v - l) / min(l, 1-l), l
}
