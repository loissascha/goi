package main

import (
	"image"
	"log"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/examples/internal/layerdemo"
	"github.com/loissascha/goi/layer"
)

func main() {
	a := layer.NewApp()
	o := layerdemo.Options("goi-popover", 4, 32)
	o.Height, o.ExclusiveZone = 40, 40
	o.Anchor = layer.AnchorLeft | layer.AnchorRight | layer.AnchorTop
	o.OnClose = a.Quit
	o.Keyboard = layer.KeyboardOnDemand
	popup := layer.Options{Width: 284, Height: 196, Renderer: o.Renderer, Theme: layerdemo.Theme(o.Theme, 14, 36)}
	var panel, child *layer.Surface
	popup.OnClose = func() { child = nil }
	a.OnError = func(err error) { log.Print(err); a.Quit() }
	volume := float32(52)
	muted := false
	var err error
	panel, err = a.Open(o, func(u *goi.UI) {
		row := u.Split(goi.Flex(1), goi.Fixed(164), goi.Fixed(80))
		row[0].Label("Panel")
		if row[1].Button("settings", "Quick settings") && child == nil {
			b, ok := row[1].WidgetBounds("settings")
			if ok {
				anchor := image.Rect(int(b.X), int(b.Y), int(b.X+b.W), int(b.Y+b.H))
				child, err = panel.Popup(anchor, true, popup, func(p *goi.UI) {
					p.Label("Volume")
					p.Slider("volume", &volume, 0, 100)
					p.Toggle("mute", "Mute", &muted)
					if p.Button("done", "Done") {
						p.Close()
					}
				})
				if err != nil {
					log.Print(err)
				}
			}
		}
		if row[2].Button("exit", "Close") {
			a.Quit()
		}
	})
	layerdemo.Check(err)
	layerdemo.Check(a.Run())
}
