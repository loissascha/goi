// Command layers reveals a sunset over a starlit lake with a movable alpha mask.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"math/rand/v2"

	"github.com/loissascha/goi"
)

const (
	width  = 960
	height = 540
	sunX   = 540
	sunY   = 192
	lakeY  = 338
)

var modes = []goi.BlendMode{
	goi.BlendNormal, goi.BlendMultiply, goi.BlendScreen, goi.BlendOverlay,
	goi.BlendDarken, goi.BlendLighten, goi.BlendDifference,
}

var labels = []string{"Normal", "Multiply", "Screen", "Overlay", "Darken", "Lighten", "Difference"}

type settings struct {
	center  image.Point
	masked  bool
	mode    int
	opacity float32
}

func defaults() settings {
	return settings{center: image.Pt(sunX, 260), masked: true, opacity: 1}
}

type scene struct {
	night, sunset *image.NRGBA
	mask          *image.Alpha
	preview       *goi.Surface
	current, last settings
	open          bool
}

func main() {
	renderer := flag.String("renderer", "", "renderer (software, gles or metal)")
	flag.Parse()
	preview, err := goi.NewSurface(width, height)
	if err != nil {
		log.Fatal(err)
	}
	s := scene{preview: preview, mask: spotlight(), current: defaults()}
	s.night, s.sunset = landscape()
	if err := goi.Run(goi.Options{
		Title: "Afterglow • Goi layers", Renderer: *renderer, OnDemand: true,
		Width: 1000, Height: 710, MinWidth: 400, MinHeight: 420,
	}, s.frame); err != nil {
		log.Fatal(err)
	}
}

func (s *scene) frame(u *goi.UI) {
	header := u.Split(goi.Flex(1), goi.Fixed(136), goi.Fixed(80))
	header[0].Label("Afterglow", u.HeadingStyle())
	if header[2].Button("reset", "Reset") {
		s.current = defaults()
		s.open = false
	}
	header[1].Checkbox("mask", "Alpha mask", &s.current.masked)

	sizes := []goi.ColumnSize{goi.Fixed(94), goi.Flex(1)}
	if u.AvailableWidth() >= 580 {
		sizes = []goi.ColumnSize{goi.Fixed(94), goi.Fixed(168), goi.Fixed(64), goi.Flex(1)}
	}
	row := u.Split(sizes...)
	row[0].Label("Blend mode")
	row[1].Select("blend", "Normal", labels, &s.current.mode, &s.open, goi.SelectOptions{Mode: goi.SelectPopup})
	opacity := row[2:]
	if len(opacity) == 0 {
		opacity = u.Split(sizes...)
	}
	opacity[0].Label("Opacity")
	opacity[1].Slider("opacity", &s.current.opacity, 0, 1, goi.SliderOptions{
		ShowValue: true, Step: .01,
		Format: func(v float32) string { return fmt.Sprintf("%.0f%%", v*100) },
	})
	hint := "Drag across the lake or sky to reveal the sunset. Turn off Alpha mask to blend the whole scene."
	if !s.current.masked {
		hint = "The sunset covers the whole scene. Turn on Alpha mask to move the spotlight."
	}
	u.Label(hint, goi.LabelStyle{Text: u.Theme.Muted, Wrap: true})
	scale := min(u.AvailableWidth()/width, u.AvailableHeight()/height)
	if scale <= 0 {
		return
	}
	u.Center(width*scale, func(body *goi.UI) {
		body.InteractiveCanvas("lake", height*scale, func(_ *goi.Renderer, b goi.Rect, p goi.Pointer) error {
			if s.current.masked && !p.Cancelled && (p.Held || p.JustReleased(goi.LeftButton)) {
				s.current.center = image.Pt(
					max(0, min(width-1, int(p.X/scale))),
					max(0, min(height-1, int(p.Y/scale))),
				)
			}
			if err := s.compose(); err != nil {
				return err
			}
			return body.DrawImageLinear(s.preview.Image(), b)
		}, goi.CanvasOptions{Cursor: goi.CursorCrosshair})
	})
}

func (s *scene) compose() error {
	if s.current == s.last {
		return nil
	}
	// The opaque night layer replaces every pixel of the previous frame.
	if err := s.preview.Composite(s.night, image.Point{}, 1); err != nil {
		return err
	}
	opts := goi.CompositeOptions{Mode: modes[s.current.mode]}
	if s.current.masked {
		// Slide a source-sized window over one feathered disk. Composite
		// aligns the subimage's nonzero origin with the sunset's top left.
		offset := image.Pt(width, height).Sub(s.current.center)
		opts.Mask = s.mask.SubImage(s.sunset.Bounds().Add(offset))
	}
	if err := s.preview.Composite(s.sunset, image.Point{}, s.current.opacity, opts); err != nil {
		return err
	}
	s.last = s.current
	return nil
}

func spotlight() *image.Alpha {
	m := image.NewAlpha(image.Rect(0, 0, 2*width, 2*height))
	for y := -250; y <= 250; y++ {
		for x := -250; x <= 250; x++ {
			t := max(0., min(1., (250-math.Hypot(float64(x), float64(y)))/85))
			m.SetAlpha(width+x, height+y, color.Alpha{A: uint8(255 * t * t * (3 - 2*t))})
		}
	}
	return m
}

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	t = max(0, min(1, t))
	channel := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t) }
	return color.NRGBA{channel(a.R, b.R), channel(a.G, b.G), channel(a.B, b.B), 255}
}

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{uint8(hex >> 16), uint8(hex >> 8), uint8(hex), 255}
}

// Draw both exposures together so the ridges and their reflections register.
func landscape() (*image.NRGBA, *image.NRGBA) {
	rng := rand.New(rand.NewPCG(7, 3))
	bounds := image.Rect(0, 0, width, height)
	night, sunset := image.NewNRGBA(bounds), image.NewNRGBA(bounds)
	for y := range lakeY {
		t := float64(y) / lakeY
		dusk := mix(rgb(0x100f38), rgb(0x55bbcf), t*t)
		warm := mix(rgb(0x652673), rgb(0xff6566), t*1.6)
		warm = mix(warm, rgb(0xffd482), (t-.45)*2)
		for x := range width {
			d := math.Hypot(float64(x-sunX), float64(y-sunY))
			glow := mix(warm, rgb(0xffca60), math.Exp(-d*d/18000))
			sunset.SetNRGBA(x, y, mix(glow, rgb(0xfff9cc), 67-d))
			star := 0.
			if rng.Float64() < .003 {
				star = rng.Float64()
			}
			night.SetNRGBA(x, y, mix(dusk, rgb(0xf4ffff), star))
		}
	}

	// Each row gives ridge heights at 96-pixel intervals, back to front.
	for i, ridge := range [][11]int{
		{202, 164, 220, 147, 234, 284, 271, 205, 132, 194, 149},
		{149, 229, 187, 252, 268, 307, 294, 263, 225, 156, 227},
		{246, 202, 268, 281, 317, 334, 320, 291, 268, 221, 175},
	} {
		cool := rgb([3]uint32{0x3876a1, 0x254476, 0x172550}[i])
		warm := rgb([3]uint32{0xe37368, 0xa54261, 0x522856}[i])
		for x := range width {
			k, f := x/96, x%96
			top := ridge[k] + (ridge[k+1]-ridge[k])*f/96
			top += int(4*math.Sin(float64(x)/12)+2*math.Sin(float64(x)/4)) + rng.IntN(4)
			for y := top; y < lakeY; y++ {
				haze := float64(y-top) / 540
				night.SetNRGBA(x, y, mix(cool, rgb(0x66c9cb), haze))
				sunset.SetNRGBA(x, y, mix(warm, rgb(0xffad74), haze))
			}
		}
	}

	for y := lakeY; y < height; y++ {
		depth := float64(y-lakeY) / (height - lakeY)
		shift := int(rng.NormFloat64() * (3 + 14*depth))
		for x := range width {
			sx := max(0, min(width-1, x+shift+rng.IntN(7)))
			sy := min(lakeY-1, 2*lakeY-y+rng.IntN(6))
			shade := .16 + .58*depth + rng.Float64()*.07
			night.SetNRGBA(x, y, mix(night.NRGBAAt(sx, sy), rgb(0x071236), shade))
			light := mix(sunset.NRGBAAt(sx, sy), rgb(0x3c1a50), shade)
			if absX := math.Abs(float64(sx - sunX)); absX < 8+depth*54 {
				light = mix(light, rgb(0xffdf83), .5+.4*math.Sin(float64(y)*2.3))
			}
			sunset.SetNRGBA(x, y, light)
		}
	}
	// Frame the water with a common foreground of silhouetted pines.
	ink := rgb(0x090d22)
	for _, edge := range []int{0, width - 1} {
		for i := 0; i < 245; i += 5 + rng.IntN(13) {
			x := edge + i
			if edge != 0 {
				x = edge - i
			}
			base := height - 90 + i/2
			h := (260 - i) * (45 + rng.IntN(65)) / 100
			for j := 0; j < height-base+h; j++ {
				r := 18
				if j < h {
					r = j * (12 + j%17 + rng.IntN(6)) / 150
				}
				for dx := -r; dx <= r; dx++ {
					night.SetNRGBA(x+dx, base-h+j, ink)
					sunset.SetNRGBA(x+dx, base-h+j, ink)
				}
			}
		}
	}
	return night, sunset
}
