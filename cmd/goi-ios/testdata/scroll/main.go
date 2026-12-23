// Simulator probe for on-demand drawing, image filtering and touch inertia.
package main

import (
	"fmt"
	"image"
	"image/color"
	"log"
	"os"

	"github.com/loissascha/goi"
)

func main() {
	mode := os.Getenv("GOI_RENDERER")
	if mode == "" {
		mode = "auto"
	}
	im := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for i, c := range []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}} {
		im.SetNRGBA(i%2, i/2, c)
	}
	var offset float32
	var taps int
	err := goi.Run(goi.Options{Renderer: mode, OnDemand: true}, func(u *goi.UI) {
		u.Canvas(1, func(r *goi.Renderer, b goi.Rect) error {
			name, err := r.Name()
			fmt.Printf("%s offset=%.1f taps=%d\n", name, offset, taps)
			return err
		})
		u.Label(fmt.Sprintf("Offset %.1f   Taps %d", offset, taps))
		u.Image(im, 90)
		u.ScrollArea("list", u.AvailableHeight(), &offset, func(list *goi.UI) {
			for i := range 300 {
				row := fmt.Sprintf("Row %d", i)
				if list.Button(row, row) {
					taps++
				}
			}
		})
	})
	if err != nil {
		log.Fatal(err)
	}
}
