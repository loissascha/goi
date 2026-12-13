package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"

	"github.com/loissascha/goi"
)

func main() {
	driver := flag.String("renderer", "", "renderer (e.g. vulkan)")
	frames := flag.Int("frames", 0, "close after this many frames; zero runs interactively")
	flag.Parse()
	count := 0
	height := float32(180)
	opts := goi.Options{Title: "GPU canvas", Renderer: *driver}
	if goi.Backend == "goiwayland" {
		opts.AppID = "io.github.loissascha.GoiCanvas"
		opts.Icon = canvasIcon()
	}
	err := goi.Run(opts, func(u *goi.UI) {
		u.Label("Drag the triangle tip. Adjust the canvas height below.")
		u.InteractiveCanvas("preview", height, func(r *goi.Renderer, b goi.Rect, p goi.Pointer) error {
			if count == 0 {
				name, err := r.Name()
				if err != nil {
					return err
				}
				fmt.Println(goi.Backend, "renderer:", name)
				if ctx, ok := goi.Vulkan(r); ok {
					if err := inspect(ctx); err != nil {
						return err
					}
				}
			}
			tip := goi.Point{X: b.X + b.W/2, Y: b.Y + 10}
			if p.Held {
				tip = goi.Point{X: b.X + p.X, Y: b.Y + p.Y}
			}
			return r.RenderGeometry(nil, []goi.Vertex{
				{Position: tip, Color: goi.FloatColor{R: 1, G: 0.65, B: 0.5, A: 1}},
				{Position: goi.Point{X: b.X + 10, Y: b.Y + b.H - 10}, Color: goi.FloatColor{G: 0.8, B: 0.7, A: 1}},
				{Position: goi.Point{X: b.X + b.W - 10, Y: b.Y + b.H - 10}, Color: goi.FloatColor{R: 0.4, B: 1, A: 1}},
			}, nil)
		})
		u.Slider("height", &height, 80, 400)
		count++
		if *frames > 0 && count >= *frames {
			u.Close()
		}
	})
	if err != nil {
		log.Fatal(err)
	}
}

// A square runtime icon without an external asset or an installed desktop file.
func canvasIcon() image.Image {
	icon := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			c := color.RGBA{24, 30, 46, 255}
			if y < 54 && 2*x >= 72-y && 2*x <= 56+y {
				c = color.RGBA{uint8(255 - y*4), 205, uint8(90 + x*2), 255}
			}
			icon.SetRGBA(x, y, c)
		}
	}
	return icon
}
