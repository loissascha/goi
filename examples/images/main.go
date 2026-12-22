// Run with go run ./examples/images or pass an SVG, PNG, GIF or JPEG as the first argument.
package main

import (
	"flag"
	"image"
	"image/color"
	"log"
	"math"
	"path/filepath"
	"strings"

	"github.com/loissascha/goi"
)

func main() {
	renderer := flag.String("renderer", "", "graphics API")
	frames := flag.Int("frames", 0, "close after this many frames; zero runs interactively")
	flag.Parse()
	img := picture(flag.Arg(0))
	theme := goi.Dark()
	night := goi.Color{R: 17, G: 21, B: 42, A: 255}
	glow := goi.Color{R: 85, G: 65, B: 122, A: 255}
	style := goi.PanelStyle{
		Background: goi.LinearGradient(goi.Color{R: 49, G: 52, B: 82, A: 240}, night),
		Padding:    16, Radius: 16,
	}
	mode := goi.ImageContain
	wallpaper := false
	nearest := false
	count := 0
	err := goi.Run(goi.Options{Title: "Image preview", Width: 640, Height: 482, Theme: &theme, Renderer: *renderer}, func(u *goi.UI) {
		if wallpaper {
			u.Background(goi.ImageBackground(img))
		} else {
			u.Background(goi.RadialGradient(glow, night))
		}
		u.Panel(style, func(p *goi.UI) {
			if nearest {
				p.ImageNearest(img, 256, mode)
			} else {
				p.Image(img, 256, mode)
			}
			cols := p.Columns(3)
			for i, name := range []string{"Contain", "Cover", "Stretch"} {
				if cols[i].Radio(name, name, mode == goi.ImageFit(i)) {
					mode = goi.ImageFit(i)
				}
			}
			p.Checkbox("nearest", "Nearest-neighbor sampling", &nearest)
			p.Checkbox("wallpaper", "Use image as window background", &wallpaper)
		})
		count++
		if *frames > 0 && count >= *frames {
			u.Close()
		}
	})
	if err != nil {
		log.Fatal(err)
	}
}

func picture(path string) image.Image {
	if path != "" {
		var img image.Image
		var err error
		if strings.EqualFold(filepath.Ext(path), ".svg") {
			img, err = goi.LoadSVGImage(path)
		} else {
			img, err = goi.LoadImage(path)
		}
		if err != nil {
			log.Fatal(err)
		}
		return img
	}
	// A square sunset makes both cropping and stretching easy to spot.
	img := image.NewNRGBA(image.Rect(0, 0, 640, 640))
	for x := range 640 {
		hill := 370 + int(48*math.Sin(float64(x)/71))
		shore := 475 + int(39*math.Cos(float64(x)/84))
		for y := range 640 {
			c := color.NRGBA{R: uint8(115 + y/5), G: uint8(80 + y/6), B: 146, A: 255}
			switch {
			case y > shore:
				c = color.NRGBA{R: 29, G: 38, B: 69, A: 255}
			case y > hill:
				c = color.NRGBA{R: 76, G: 63, B: 115, A: 255}
			case (x-320)*(x-320)+(y-270)*(y-270) < 110*110:
				c = color.NRGBA{R: 255, G: 221, B: 153, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}
