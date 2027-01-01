package main

import (
	"image"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/examples/internal/layerdemo"
	"github.com/loissascha/goi/icons"
	"github.com/loissascha/goi/layer"
)

func main() {
	o := layerdemo.Options("goi-dock", 8, 44)
	o.Anchor = layer.AnchorBottom
	o.Width, o.Height, o.ExclusiveZone = 284, 76, 76
	o.Transparent = true
	o.InputRegion = layer.RoundedRegion(image.Rect(8, 8, 276, 68), 18)
	names := []icons.Name{icons.Home, icons.Folder, icons.Search, icons.Settings, icons.Close}
	labels := []string{"Home", "Files", "Search", "Settings", "Close"}
	set := icons.System()
	items := make([]*goi.Icon, len(names))
	for i, name := range names {
		items[i] = set.Lookup(name, 48)
	}
	selected := 0
	layerdemo.Check(layer.Run(o, func(u *goi.UI) {
		// A shallow shadow outside the clickable rounded rectangle.
		for spread := float32(5); spread > 0; spread-- {
			b := goi.Rect{X: 8 - spread, Y: 10 - spread, W: 268 + 2*spread, H: 60 + 2*spread}
			layerdemo.Check(u.DrawPaint(goi.Solid(goi.Color{A: 15}), b, 18+spread))
		}
		u.Panel(goi.PanelStyle{Radius: 18, Padding: 8, MinHeight: 60}, func(p *goi.UI) {
			for i, col := range p.Columns(len(items)) {
				style := col.GhostButton()
				if i == selected {
					style = col.PrimaryButton()
				}
				style.IconSize = 24
				id := labels[i]
				if col.IconButton(id, items[i], "", style) {
					if names[i] == icons.Close {
						u.Close()
					} else {
						selected = i
					}
				}
				col.Describe(id, goi.Accessible{Name: id})
				if i == 1 {
					col.Badge(id, "")
				}
			}
		})
	}))
}
