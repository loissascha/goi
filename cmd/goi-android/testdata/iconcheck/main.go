// Command iconcheck checks the optional drawable and PackageManager bridge.
package main

import (
	"log"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/icons"
)

func main() {
	set := icons.System()
	err := goi.Run(goi.Options{Title: "Goi icons", OnDemand: true}, func(u *goi.UI) {
		for _, q := range []icons.Request{{Name: icons.Search}, {App: "io.goi.iconcheck"}, {Name: icons.Folder}} {
			q.Size, q.Scale = 48, u.Scale()
			result := set.Preview(q, u.Waker())
			if result.Pending {
				u.Label("Loading")
				continue
			}
			u.IconLabel(result.Icon, string(q.Name)+q.App+" / "+result.Source, goi.LabelStyle{Height: 64, IconSize: 48})
		}
	})
	if err != nil {
		log.Fatal(err)
	}
}
