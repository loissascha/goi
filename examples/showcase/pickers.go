package main

import (
	"time"

	"github.com/loissascha/goi"
)

type pickersDemo struct {
	color               goi.Color
	date, month, finish time.Time
}

func newPickers() pickersDemo {
	return pickersDemo{color: accents[0], date: time.Now()}
}

func (p *pickersDemo) frame(ui *goi.UI) {
	colors, dates := ui, ui
	if ui.Width >= 660 {
		cols := ui.Columns(2)
		colors, dates = cols[0], cols[1]
	}
	heading(colors, "Color picker   /   Signal color")
	colors.ColorPicker("signal-color", &p.color)
	colors.Label("Adjust the channels with Left and Right.")
	heading(dates, "Date picker   /   Broadcast date")
	dates.DatePicker("broadcast", &p.date, &p.month)
	ui.Separator()
	ui.Label("Broadcast preview   /   " + p.date.Format("Monday, 2 January 2006"))
	ui.Canvas(12, func(r *goi.Renderer, b goi.Rect) error { return fill(r, b, p.color) })
	if p.finish.IsZero() {
		if ui.Button("simulate", "Simulate save   /   Spinner and toast") {
			p.finish = time.Now().Add(2 * time.Second)
		}
	} else if time.Now().Before(p.finish) {
		ui.Spinner("Saving broadcast…")
	} else {
		p.finish = time.Time{}
		ui.Toast("Demo save complete", 3*time.Second)
	}
}
