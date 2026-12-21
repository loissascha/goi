// Command remotecheck exercises TV focus, scrolling and overlays without touch.
package main

import (
	"fmt"
	"log"

	"github.com/loissascha/goi"
)

func main() {
	columns := []string{"A", "B", "C"}
	choices := []string{"All rows", "Odd rows", "Even rows"}
	filter := 0
	var menu, dialog bool
	var item string
	status := "Select a cell to review it"
	err := goi.Run(goi.Options{Title: "Remote check", OnDemand: true}, func(u *goi.UI) {
		top := u.Columns(2)
		top[0].Select("filter", "Rows", choices, &filter, &menu, goi.SelectOptions{Mode: goi.SelectPopup})
		top[1].Label(status)
		u.ScrollArea(fmt.Sprint("rows/", filter), u.AvailableHeight(), nil, func(list *goi.UI) {
			for row := 1; row <= 40; row++ {
				if filter == 1 && row%2 == 0 || filter == 2 && row%2 != 0 {
					continue
				}
				cells := list.Columns(len(columns))
				for col, name := range columns {
					label := fmt.Sprintf("%s%02d", name, row)
					if cells[col].Button(label, label) {
						item, dialog = label, true
					}
				}
			}
		})
		u.Modal("review", &dialog, goi.ModalOptions{Width: 420, Height: 190}, func(m *goi.UI) {
			m.Label("Choose "+item+"?", m.HeadingStyle())
			buttons := m.Columns(2)
			cancel := buttons[0].Button("cancel", "Cancel")
			confirm := buttons[1].Button("confirm", "Confirm")
			if confirm {
				status = "Selected " + item
			}
			if cancel || confirm {
				m.CloseModal()
				m.RequestRedraw()
			}
		})
	})
	if err != nil {
		log.Fatal(err)
	}
}
