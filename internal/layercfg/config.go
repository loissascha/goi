// Package layercfg defines the portable data exchanged with the display owner.
package layercfg

import (
	"errors"
	"fmt"
	"image"
	"strings"
	"unicode/utf8"
)

var (
	Unsupported  = errors.New("goi/layer: native Wayland unavailable")
	Protocol     = fmt.Errorf("%w: compositor lacks zwlr_layer_shell_v1", Unsupported)
	Feature      = errors.New("goi/layer: unsupported protocol feature")
	Missing      = errors.New("goi/layer: output unavailable")
	Invalid      = errors.New("goi/layer: invalid options")
	Disconnected = errors.New("goi/layer: display disconnected")
)

type Layer uint32
type Anchor uint32
type Keyboard uint32
type Side uint8
type Alignment uint8
type Placement struct {
	Side   Side
	Align  Alignment
	Offset image.Point
}
type Margins struct{ Top, Right, Bottom, Left int }

// Output describes a single connection's live global. Missing fields are zero.
type Output struct {
	ID                                      uint32
	Name, Description, Make, Model          string
	X, Y, Width, Height                     int // logical, from xdg-output
	WidthMM, HeightMM                       int
	PixelWidth, PixelHeight, RefreshMilliHz int
	Scale, Transform                        int
}

type Config struct {
	Placement                    Placement
	Namespace, Output            string
	OutputID                     uint32
	Layer                        Layer
	Anchor                       Anchor
	Width, Height, ExclusiveZone int
	Margins                      Margins
	Keyboard                     Keyboard
	InputRegion                  []image.Rectangle
}

func (p Placement) Valid() bool {
	return p.Side <= 3 && p.Align <= 2 && p.Offset.X >= -32768 && p.Offset.X <= 32768 && p.Offset.Y >= -32768 && p.Offset.Y <= 32768
}

func (o Config) Validate() error {
	if !o.Placement.Valid() {
		return Invalid
	}
	if o.Layer > 3 || o.Anchor > 15 || o.Keyboard > 2 || o.Width < 0 || o.Height < 0 || o.Width > 32768 || o.Height > 32768 ||
		o.Width == 0 && o.Anchor&12 != 12 || o.Height == 0 && o.Anchor&3 != 3 ||
		o.OutputID != 0 && o.Output != "" || len(o.Namespace) > 1024 || !utf8.ValidString(o.Namespace) || strings.ContainsRune(o.Namespace, 0) || len(o.InputRegion) > 512 {
		return Invalid
	}
	for _, n := range []int{o.ExclusiveZone, o.Margins.Top, o.Margins.Right, o.Margins.Bottom, o.Margins.Left} {
		if n < -1<<30 || n > 1<<30 {
			return Invalid
		}
	}
	for _, r := range o.InputRegion {
		if r.Empty() || r.Min.X < 0 || r.Min.Y < 0 || r.Max.X > 32768 || r.Max.Y > 32768 {
			return Invalid
		}
	}
	return nil
}
