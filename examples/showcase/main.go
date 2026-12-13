// Command showcase is a live catalog of Goi widgets. Run it with
// go run ./examples/showcase or go run -tags sdl3 ./examples/showcase.
package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/loissascha/goi"
)

// Keep application state outside the frame callback. Each control below has
// a stable ID, even when its visible label or position changes.
type gallery struct {
	draft, title   string
	grid, tipsOpen bool
	dots           bool
	palette        int
	pickerOpen     bool
	level          float32
	x, y           float32
}

func defaults() gallery {
	return gallery{
		title: "Morning signal", grid: true, tipsOpen: true, pickerOpen: true,
		level: 65, x: 0.65, y: 0.35,
	}
}

func main() {
	g := defaults()
	options := goi.Options{Title: "Goi · Widget gallery", Width: 1000, Height: 590}
	if err := goi.Run(options, g.frame); err != nil {
		log.Fatal(err)
	}
}

func (g *gallery) frame(ui *goi.UI) {
	// A Row gives each function an equal-width column. Within a column
	// widgets stack vertically, and a nested Row starts a fresh set of columns.
	title := func() { ui.Label("Goi  /  Widget gallery") }
	actions := func() {
		ui.Row(
			func() {
				if ui.Button("reset", "Reset all") {
					*g = defaults()
				}
			},
			func() {
				if ui.Button("close", "Close") {
					ui.Close()
				}
			},
		)
	}
	if ui.Width >= 480 {
		ui.Row(title, actions)
	} else {
		title()
		actions()
	}
	ui.Separator()

	// Reuse the same sections and IDs when the window becomes too narrow.
	if ui.Width >= 880 {
		ui.Row(
			func() { g.inputs(ui) },
			func() { g.settings(ui) },
			func() { g.preview(ui) },
		)
	} else {
		g.inputs(ui)
		ui.Separator()
		g.settings(ui)
		ui.Separator()
		g.preview(ui)
	}
	// This separator resumes below the tallest column.
	ui.Separator()
	if ui.Width >= 880 {
		ui.Label(fmt.Sprintf("Backend: %s    /    Tab moves focus    /    Resize to stack columns", goi.Backend))
	} else {
		ui.Label("Backend: " + goi.Backend)
	}
}

// A local style change: only this label uses the accent color.
func heading(ui *goi.UI, text string) {
	previous := ui.Theme.Text
	ui.Theme.Text = ui.Theme.Accent
	ui.Label(text)
	ui.Theme.Text = previous
}

func (g *gallery) inputs(ui *goi.UI) {
	heading(ui, "01   /   Text field & button")
	submit := ui.TextField("title", "Name your signal...", &g.draft)
	// Always declare the button, even on a frame where Enter was pressed.
	if ui.Button("apply", "Apply title") || submit {
		if name := strings.TrimSpace(g.draft); name != "" {
			g.title = name
			g.draft = ""
		}
	}
	ui.Label("Label: " + g.title)
	ui.Separator()

	heading(ui, "Checkbox & radio buttons")
	ui.Checkbox("grid", "Show canvas grid", &g.grid)
	ui.Row(
		func() {
			if ui.Radio("bars", "Bars", !g.dots) {
				g.dots = false
			}
		},
		func() {
			if ui.Radio("dots", "Dots", g.dots) {
				g.dots = true
			}
		},
	)

	// Disclosure returns its current open state. Its children are ordinary widgets.
	if ui.Disclosure("tips", "Tips", &g.tipsOpen) {
		ui.Label("Drag the marker in the preview.")
	}
}

var palettes = []string{"Mint", "Apricot", "Iris"}
var accents = []goi.Color{
	{R: 105, G: 203, B: 183, A: 255},
	{R: 255, G: 171, B: 112, A: 255},
	{R: 176, G: 151, B: 255, A: 255},
}

func (g *gallery) settings(ui *goi.UI) {
	heading(ui, "02   /   Select a palette")
	ui.Select("palette", "Pick a color", palettes, &g.palette, &g.pickerOpen)
	ui.Separator()

	previous := ui.Theme.Accent
	ui.Theme.Accent = accents[g.palette]
	heading(ui, "Slider & progress")
	ui.Slider("level", &g.level, 0, 100)
	ui.Label(fmt.Sprintf("Signal level: %.0f%%", g.level))
	// Progress expects a fraction between zero and one.
	ui.Progress(g.level / 100)
	ui.Theme.Accent = previous
}
