package main

import (
	"fmt"
	"log"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/examples/internal/layerdemo"
	"github.com/loissascha/goi/layer"
	"github.com/loissascha/goi/theme"
)

func main() {
	a := layer.NewApp()
	o := layerdemo.Options("goi-panel", 4, 32)
	o.Height, o.ExclusiveZone = 40, 40
	o.Anchor = layer.AnchorTop | layer.AnchorLeft | layer.AnchorRight
	o.OnClose = a.Quit
	count := 0
	panel, err := a.Open(o, func(u *goi.UI) {
		now := u.Now()
		u.RequestRedrawAt(now.Truncate(time.Minute).Add(time.Minute))
		row := u.Split(goi.Fixed(100), goi.Fixed(90), goi.Flex(1), goi.Fixed(80))
		if row[0].Button("increment", "Count") {
			count++
		}
		if count > 0 {
			row[0].Badge("increment", fmt.Sprint(count))
		}
		if row[1].Button("reset", "Reset") {
			count = 0
		}
		row[2].Label(now.Format("Monday  15:04"), goi.LabelStyle{Align: goi.AlignCenter})
		if row[3].Button("exit", "Close") {
			u.Close()
		}
	})
	layerdemo.Check(err)
	stop, err := theme.WatchGlobal(func(t *goi.Theme, err error) {
		if err != nil {
			log.Print(err)
			return
		}
		if err = panel.SetTheme(*layerdemo.Theme(t, 4, 32)); err != nil {
			log.Print(err)
		}
	})
	if err == nil {
		defer stop()
	} else {
		log.Print(err)
	}
	layerdemo.Check(a.Run())
}
