//go:build !sdl3

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"strconv"
	"syscall/js"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/benchmarks"
)

// Model six completed downloads at a time with three cache goroutines.
// Generate JPEGs before the first frame so network and encoding are excluded.
func decoder(scenario string, posters []image.Image) func() {
	type result struct {
		id  int
		img image.Image
	}
	jobs := make(chan int, 36)
	done := make(chan result, 36)
	encoded := make([]bytes.Buffer, 36)
	for id := range encoded {
		if err := jpeg.Encode(&encoded[id], benchmarks.Poster(id), nil); err != nil {
			panic(err)
		}
	}
	for range 3 {
		go func() {
			for id := range jobs {
				r := bytes.NewReader(encoded[id].Bytes())
				var img *image.NRGBA
				var err error
				if scenario == "#decode-go" {
					var src image.Image
					src, _, err = image.Decode(r)
					if err == nil {
						img = image.NewNRGBA(src.Bounds())
						draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
					}
				} else {
					img, err = goi.ReadImageNRGBA(r)
				}
				if err != nil || img.Rect != image.Rect(0, 0, 342, 513) || img.Pix[3] != 255 {
					panic(fmt.Sprintf("poster %d: invalid decode: %v", id, err))
				}
				done <- result{id, img}
			}
		}()
	}
	frame, loaded := 0, 0
	return func() {
		if !js.Global().Get("measuring").Truthy() {
			return
		}
		if frame < 60 && frame%10 == 0 {
			for i := range 6 {
				jobs <- frame/10*6 + i
			}
			if frame == 50 {
				close(jobs)
			}
		}
		frame++
		for len(done) != 0 {
			r := <-done
			posters[r.id] = r.img
			loaded++
		}
		js.Global().Set("loaded", loaded)
	}
}

func main() {
	scenario := js.Global().Get("location").Get("hash").String()
	items := make([]goi.CollectionItem, 10000)
	for i := range items {
		items[i].ID = strconv.Itoa(i)
		items[i].Label = "Example movie " + items[i].ID
	}
	var posters [40]image.Image
	var update func()
	if scenario == "#decode-go" || scenario == "#decode-worker" || scenario == "#decode-fallback" {
		update = decoder(scenario, posters[:36])
	} else if scenario != "#text" && scenario != "#idle" {
		for i := range posters {
			posters[i] = benchmarks.Poster(i)
		}
	}
	var selection goi.Selection
	if err := goi.Run(goi.Options{Title: "Goi frame benchmark"}, func(u *goi.UI) {
		if update != nil {
			update()
		}
		first := true
		width, height := float32(250), float32(500)
		switch scenario {
		case "#text", "#idle":
			width, height = 190, 48
		case "#tiles":
			width, height = 150, 160
		}
		u.GridView("grid", items, &selection, u.AvailableHeight(), goi.CollectionOptions{
			MinCellWidth: width, Style: goi.ListStyle{RowHeight: height},
			Layout: func(c *goi.UI, cell goi.CollectionCell) {
				c.Theme.Gap = 0
				i, _ := strconv.Atoi(cell.Item.ID)
				if first {
					js.Global().Set("topCell", fmt.Sprintf("%d:%.2f", i, cell.Bounds.Y))
					first = false
				}
				if p := posters[i%len(posters)]; p != nil || update != nil {
					c.Image(p, height*.8)
				}
				c.Label(cell.Item.Label, goi.LabelStyle{Align: goi.AlignCenter})
			},
		})
	}); err != nil {
		panic(err)
	}
}
