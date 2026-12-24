// Command iconset ships its own drawing tools inside the executable.
package main

import (
	"embed"
	"log"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/icons"
)

//go:embed tools
var artwork embed.FS

func main() {
	tools, err := icons.FromFS(artwork, "tools")
	if err != nil {
		log.Fatal(err)
	}
	// Bundle every dependency. Use icons.Global() first to allow overrides.
	set := icons.Chain(tools, icons.Lucide())
	names := append(tools.Names(), icons.Save)
	selected := names[0]
	if err := goi.Run(goi.Options{Title: "Embedded icon set", Width: 440, Height: 440, OnDemand: true}, func(u *goi.UI) {
		u.Label("Drawing tools", u.HeadingStyle())
		for _, n := range names {
			r := set.Preview(icons.Request{Name: n, Size: 24, Scale: u.Scale()}, u.Waker())
			if u.IconButton(string(n), r.Icon, string(n), goi.ButtonStyle{IconSize: 24}) {
				selected = n
			}
		}
		r := set.Preview(icons.Request{Name: selected, Size: 80, Scale: u.Scale()}, u.Waker())
		u.Icon(r.Icon, 80, goi.IconStyle{Tint: u.Theme.Accent, Align: goi.AlignCenter})
		if !r.Pending {
			u.Label(string(selected)+" · "+r.Source, goi.LabelStyle{Align: goi.AlignCenter})
		}
	}); err != nil {
		log.Fatal(err)
	}
}
