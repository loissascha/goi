//go:build !sdl3

package main

import (
	"fmt"
	"image"
	"strconv"
	"syscall/js"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/benchmarks"
)

func main() {
	scenario := js.Global().Get("location").Get("hash").String()
	items := make([]goi.CollectionItem, 10000)
	for i := range items {
		items[i].ID = strconv.Itoa(i)
		items[i].Label = "Example movie " + items[i].ID
	}
	var posters [40]image.Image
	if scenario != "#text" && scenario != "#idle" {
		for i := range posters {
			posters[i] = benchmarks.Poster(i)
		}
	}
	var selection goi.Selection
	if err := goi.Run(goi.Options{Title: "Goi frame benchmark"}, func(u *goi.UI) {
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
				if p := posters[i%len(posters)]; p != nil {
					c.Image(p, height*.8)
				}
				c.Label(cell.Item.Label, goi.LabelStyle{Align: goi.AlignCenter})
			},
		})
	}); err != nil {
		panic(err)
	}
}
