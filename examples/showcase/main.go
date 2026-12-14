// Command showcase is a live catalog of Goi widgets. Run it with
// go run ./examples/showcase or go run -tags sdl3 ./examples/showcase.
package main

import (
	"flag"
	"fmt"
	"log"
	"strings"

	"github.com/loissascha/goi"
)

// Keep application state outside the frame callback. Each control below has
// a stable ID, even when its visible label or position changes.
type gallery struct {
	desktop        *desktopDemo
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
	renderer := flag.String("renderer", "", "renderer supported by the selected backend")
	tray := flag.Bool("tray", false, "keep running in the tray after the window closes")
	hidden := flag.Bool("tray-only", false, "start in the tray without opening a window")
	flag.Parse()
	g := defaults()
	g.desktop = newDesktopDemo()
	options := goi.Options{Title: "Goi · Widget gallery", Width: 1000, Height: 650, Renderer: *renderer,
		AppID: "io.github.loissascha.GoiShowcase", OnDrop: g.desktop.dropped}
	var err error
	if *tray || *hidden {
		err = g.runInTray(options, *hidden)
	} else {
		err = goi.Run(options, g.frame)
	}
	g.desktop.close()
	if err != nil {
		log.Fatal(err)
	}
}

// Keep the gallery, including its values, alive across window lifetimes.
func (g *gallery) runInTray(o goi.Options, hidden bool) error {
	app := goi.NewApp(goi.AppOptions{ID: o.AppID, Name: o.Title, Icon: trayImage()})
	o.AppID, o.Title = "", "" // inherit the application identity
	d := g.desktop
	d.app = app
	o.OnClose = func(*goi.Renderer) {
		if d.cancel != nil {
			d.cancel()
		}
	}
	open := func() { app.OpenWindow(o, g.frame) }
	page := func(desktop bool) func() {
		return func() { d.visible = desktop; d.dialog = ""; open() }
	}
	err := app.SetTray(goi.TrayOptions{Activate: open, Menu: []goi.MenuItem{
		{Label: "Open", Action: open},
		{Label: "Pages", Submenu: []goi.MenuItem{
			{Label: "Widgets", Action: page(false)},
			{Label: "Desktop", Action: page(true)},
		}},
		{Label: "Show backend in title", Checkable: true, OnToggle: func(on bool) { d.showBackend = on }},
		{Label: "Close window", Action: app.CloseWindow},
		{Separator: true},
		{Label: "Quit", Action: app.Quit},
	}})
	if err != nil {
		return err
	}
	if !hidden {
		open()
	}
	return app.Run()
}

func (g *gallery) frame(ui *goi.UI) {
	if g.desktop.app != nil {
		title := "Goi · Widget gallery"
		if g.desktop.showBackend {
			title += " · " + goi.Backend
		}
		if ui.Window().State().Title != title {
			ui.Window().SetTitle(title)
		}
	}
	g.desktop.poll()
	if g.desktop.visible {
		g.desktop.frame(ui)
		return
	}
	g.header(ui)
	ui.Separator()

	// Reuse the same sections and IDs when the window becomes too narrow.
	if ui.Width >= 880 {
		cols := ui.Columns(3)
		g.inputs(cols[0])
		g.settings(cols[1])
		g.preview(cols[2])
	} else {
		g.inputs(ui)
		ui.Separator()
		g.settings(ui)
		ui.Separator()
		g.preview(ui)
	}
	// This separator resumes below the tallest column.
	ui.Separator()
	layoutGuide(ui)
	ui.Separator()
	if ui.Width >= 880 {
		ui.Label(fmt.Sprintf("Backend: %s    /    Tab moves focus    /    Resize to stack columns", goi.Backend))
	} else {
		ui.Label("Backend: " + goi.Backend)
	}
}

func (g *gallery) header(ui *goi.UI) {
	title, actions := ui, ui
	if ui.Width >= 480 {
		// Let the title grow while the buttons keep a predictable width.
		header := ui.Split(goi.Flex(1), goi.Fixed(320))
		title, actions = header[0], header[1]
	}
	title.Label("Goi  /  Widget gallery")

	// Nest a second group inside the right column, or below the title on narrow windows.
	buttons := actions.Columns(3)
	if buttons[0].Button("desktop", "Desktop") {
		g.desktop.visible = true
	}
	if buttons[1].Button("reset", "Reset all") {
		d := g.desktop
		*g = defaults()
		g.desktop = d
	}
	if buttons[2].Button("close", "Close") {
		ui.Close()
	}
}

// Resize the window: the first strip stays fixed, and the last gets twice
// the space of the middle one. The numbers are live widths in logical units.
func layoutGuide(ui *goi.UI) {
	parts := ui.Split(goi.Fixed(160), goi.Flex(1), goi.Flex(2))
	for i, name := range []string{"Fixed(160)", "Flex(1)", "Flex(2)"} {
		part := parts[i]
		part.Theme.Accent = accents[i]
		part.Progress(1) // A full bar marks the exact extent of each region.
		if part.Width >= 115 {
			part.Label(fmt.Sprintf("%s  ·  %.0f", name, part.Width))
		} else {
			part.Label(name)
		}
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
	modes := ui.Columns(2)
	if modes[0].Radio("bars", "Bars", !g.dots) {
		g.dots = false
	}
	if modes[1].Radio("dots", "Dots", g.dots) {
		g.dots = true
	}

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
