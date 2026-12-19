// Command colors compares the built-in color picker layouts.
package main

import (
	"fmt"
	"log"
	"slices"

	"github.com/loissascha/goi"
)

func main() {
	palette := []goi.Color{goi.HSV(12, .8, .95), goi.HSV(42, .8, 1), goi.HSV(165, .7, .85), goi.HSV(210, .7, .9), goi.HSV(275, .6, 1)}
	c := palette[2]
	var recent []goi.Color
	err := goi.Run(goi.Options{Title: "Goi colors", Width: 760, Height: 640, MinWidth: 340, MinHeight: 320}, func(u *goi.UI) {
		u.Label("Shared color   /   " + goi.Hex(c))
		left, right := u, u
		if u.Width >= 680 {
			cols := u.Columns(2)
			left, right = cols[0], cols[1]
		}
		left.Label("Click the swatch for a wheel")
		left.ColorPicker("compact", &c, goi.ColorPickerOptions{Mode: goi.ColorPickerCompact, HideValue: true, Palette: palette})
		left.Label("Click the preview for a square")
		left.ColorPicker("channels", &c, goi.ColorPickerOptions{Shape: goi.ColorSquare, EditHex: true})
		right.Label("Wheel and palette")
		right.ColorPicker("expanded", &c, goi.ColorPickerOptions{Mode: goi.ColorPickerExpanded, PickerSize: 240, Palette: palette, Format: goi.ColorRGB})
		if left.State("compact").EditCommitted || left.State("channels").EditCommitted || right.State("expanded").EditCommitted {
			if j := slices.Index(recent, c); j >= 0 {
				recent = slices.Delete(recent, j, j+1)
			}
			recent = slices.Insert(recent, 0, c)
			recent = recent[:min(6, len(recent))]
		}
		if len(recent) > 0 {
			left.Label("Recent colors")
			slots := left.Columns(6)
			for j, v := range recent {
				if slots[j].ColorSwatch(fmt.Sprintf("recent-%d", j), v) {
					c = v
				}
			}
		}
	})
	if err != nil {
		log.Fatal(err)
	}
}
