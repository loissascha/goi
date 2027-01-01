package main

import (
	"fmt"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/examples/internal/layerdemo"
	"github.com/loissascha/goi/layer"
)

func main() {
	a := layer.NewApp()
	o := layerdemo.Options("goi-outputs", 4, 32)
	o.Anchor = layer.AnchorTop | layer.AnchorLeft | layer.AnchorRight
	o.Height, o.ExclusiveZone = 40, 40
	panels := map[uint32]*layer.Surface{}
	current := map[uint32]layer.Output{}
	a.OnOutputs = func(outputs []layer.Output) {
		fmt.Printf("Outputs: %d\n", len(outputs))
		next := map[uint32]layer.Output{}
		for _, output := range outputs {
			id := output.ID
			next[id] = output
			if p := panels[id]; p != nil {
				if current[id] != output {
					p.RequestRedraw()
				}
				continue
			}
			opts := o
			opts.OutputID = id
			opts.OnClose = func() { delete(panels, id) }
			n := 0
			var lastScale float32
			p, err := a.Open(opts, func(u *goi.UI) {
				info := current[id]
				if lastScale != u.Scale() {
					lastScale = u.Scale()
					fmt.Printf("%s: %.1fx\n", info.Name, lastScale)
				}
				row := u.Split(goi.Flex(1), goi.Fixed(140), goi.Fixed(120))
				row[0].Label(fmt.Sprintf("%s (#%d) • %dx%d logical • %.1fx", info.Name, id, info.Width, info.Height, u.Scale()))
				if row[1].Button("count", fmt.Sprintf("Clicks: %d", n)) {
					n++
				}
				if row[2].Button("quit", "Close all") {
					a.Quit()
				}
			})
			layerdemo.Check(err)
			panels[id] = p
		}
		for id, p := range panels {
			if _, ok := next[id]; !ok {
				p.Close()
			}
		}
		current = next
	}
	layerdemo.Check(a.Run())
}
