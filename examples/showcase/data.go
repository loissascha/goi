package main

import (
	"fmt"

	"github.com/loissascha/goi"
)

type dataDemo struct {
	stations []string
	rows     [][]string
	notes    []string
	selected int
}

var stationNames = []string{
	"North Pier", "Beacon Hill", "Pine Ridge", "Old Harbor", "West Lake", "East Bank",
	"Windmill", "Summit", "South Gate", "River Bend", "Hilltop", "Lighthouse",
}

func newDataDemo() dataDemo {
	d := dataDemo{stations: stationNames}
	for j, name := range d.stations {
		d.rows = append(d.rows, []string{name, fmt.Sprintf("%.1f MHz", 88.1+float64(j)*1.6), fmt.Sprintf("%d%%", 95-j*4)})
		d.notes = append(d.notes, "")
	}
	d.notes[0] = "Clear signal at sunrise.\nCheck the level again this evening."
	return d
}

func (d *dataDemo) frame(ui *goi.UI) {
	heading(ui, "Signal log   /   Select a station to edit its notes")
	list, table := ui, ui
	if ui.Width >= 660 {
		cols := ui.Split(goi.Flex(1), goi.Flex(2))
		list, table = cols[0], cols[1]
	}
	list.Label("List view")
	height := 6 * ui.Theme.Height
	list.ListView("stations", d.stations, &d.selected, height)
	list.Tooltip("stations", "Scroll or use Up and Down")
	table.Label("Table")
	table.Table("readings", []string{"Station", "Frequency", "Level"}, d.rows, &d.selected, height)
	table.Tooltip("readings", "Select a row to open its notes")
	heading(ui, "Text area   /   "+d.stations[d.selected])
	ui.TextArea("notes/"+d.stations[d.selected], "Write a note…", &d.notes[d.selected], 120)
	ui.Label("Hover over a list or table for a tooltip. Each page has its own scroll area.")
}
