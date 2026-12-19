// Command showcase is a live catalog of Goi widgets. Run it with
// go run ./examples/showcase or go run -tags sdl3 ./examples/showcase.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"log"
	"strings"

	"github.com/loissascha/goi"
)

const (
	widgetsPage = iota
	dataPage
	workspacePage
	pickersPage
	desktopPage
	pageCount
)

var pages = []string{"Widgets", "Data", "Workspace", "Pickers", "Desktop"}

//go:embed check.svg
var checkSVG []byte

var checkIcon = func() *goi.Icon {
	icon, err := goi.NewSVGIcon(checkSVG)
	if err != nil {
		panic(err)
	}
	return icon
}()

// Keep application state outside the frame callback. Each control below has
// a stable ID, even when its visible label or position changes.
type gallery struct {
	inspect      bool
	inspector    goi.Inspector
	source       sourceView
	confirmReset bool
	desktop      *desktopDemo
	page         int
	offsets      [pageCount]float32
	data         dataDemo
	workspace    workspaceDemo
	pickers      pickersDemo
	widgetSettings
}

type widgetSettings struct {
	draft, title   string
	grid, tipsOpen bool
	dots           bool
	palette        int
	pickerOpen     bool
	level          float32
	start, end     float32
	x, y           float32
}

func defaults() gallery {
	return gallery{
		data:           newDataDemo(),
		workspace:      newWorkspace(),
		pickers:        newPickers(),
		widgetSettings: defaultSettings(),
	}
}

func defaultSettings() widgetSettings {
	return widgetSettings{
		title: "Morning signal", grid: true, tipsOpen: true,
		level: 65, start: 20, end: 80, x: 0.65, y: 0.35,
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
		AppID: "io.github.loissascha.GoiShowcase", Icon: trayImage(), OnDrop: g.desktop.dropped}
	if goi.Backend == "goiweb" {
		options.ScreenReader = true
		options.OnDropDocuments = g.desktop.droppedDocuments
	}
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
	var menu []goi.MenuItem
	for index, label := range pages {
		menu = append(menu, goi.MenuItem{Label: label, Action: func() { g.page = index; d.dialog = ""; open() }})
	}
	err := app.SetTray(goi.TrayOptions{Activate: open, Menu: []goi.MenuItem{
		{Label: "Open", Action: open},
		{Label: "Pages", Submenu: menu},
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
			title += " · " + ui.Window().State().Backend
		}
		if ui.Window().State().Title != title {
			ui.Window().SetTitle(title)
		}
	}
	g.desktop.poll()
	if g.desktop.showPage {
		g.page = desktopPage
		g.desktop.showPage = false
	}
	if g.desktop.dialog != "" {
		if g.inspect {
			ui.Inspect(&g.inspector)
		}
		g.desktop.frame(ui)
		return
	}
	styles := goi.WidgetStyles{
		Scrollbar: goi.ScrollbarStyle{Width: 10, Padding: 2},
		Tabs:      goi.TabsStyle{SelectedBackground: goi.Solid(ui.Theme.Hover), Gap: 2, IndicatorWidth: 2},
		TextField: goi.TextFieldStyle{BorderWidth: 1, BorderColor: ui.Theme.Hover, FocusBorderColor: ui.Theme.Accent},
	}
	ui.Theme.Styles = &styles
	height := ui.Theme.Height
	if ui.AvailableWidth() < wideNavigation {
		height += ui.Theme.Height + ui.Theme.Gap
	}
	regions := ui.SplitVertical(goi.Fixed(height), goi.Flex(1))
	header, content := regions[0], regions[1]
	g.navigation(header)
	content.ScrollArea("page/"+pages[g.page], content.AvailableHeight(), &g.offsets[g.page], func(page *goi.UI) {
		switch g.page {
		case widgetsPage:
			g.widgets(page)
		case dataPage:
			g.data.frame(page)
		case workspacePage:
			g.workspace.frame(page)
		case pickersPage:
			g.pickers.frame(page)
		case desktopPage:
			g.desktop.frame(page)
		}
	})
	ui.Modal("reset-dialog", &g.confirmReset, goi.ModalOptions{Width: 440, Height: 205, DismissOutside: true}, func(m *goi.UI) {
		switch m.Dialog("reset-choice", "Reset all settings?", "This restores the gallery defaults.", "Reset", "Cancel", goi.DialogOptions{
			Title: m.HeadingStyle(), Message: goi.LabelStyle{Wrap: true},
			Accept: m.DangerButton(), Cancel: m.OutlineButton(),
		}) {
		case goi.DialogAccepted:
			g.widgetSettings = defaultSettings()
			g.confirmReset = false
		case goi.DialogCanceled:
			g.confirmReset = false
		}
	})
}

func (g *gallery) widgets(ui *goi.UI) {
	g.header(ui)
	ui.Separator()

	// Reuse the same sections and IDs when the window becomes too narrow.
	if ui.AvailableWidth() >= 880 {
		cols := ui.Columns(3)
		cols[0].Scope("form", g.inputs)
		g.settings(cols[1])
		g.preview(cols[2])
	} else {
		ui.Scope("form", g.inputs)
		ui.Separator()
		g.settings(ui)
		ui.Separator()
		g.preview(ui)
	}
	// This separator resumes below the tallest column.
	ui.Separator()
	ui.Center(960, layoutGuide)
	ui.Separator()
	if ui.Width >= 880 {
		ui.Label(fmt.Sprintf("Backend: %s    /    Tab moves focus    /    Resize to stack columns", ui.Window().State().Backend))
	} else {
		ui.Label("Backend: " + ui.Window().State().Backend)
	}
}

func (g *gallery) header(ui *goi.UI) {
	title, actions := ui, ui
	if ui.Width >= 480 {
		// Let the title grow while the buttons keep a predictable width.
		header := ui.Split(goi.Flex(1), goi.Fixed(215))
		title, actions = header[0], header[1]
	}
	heading := title.HeadingStyle()
	heading.Ellipsis = true
	title.Label("Goi  /  Widget gallery", heading)

	// Nest a second group inside the right column, or below the title on narrow windows.
	buttons := actions.Columns(2)
	if buttons[0].Button("reset", "Reset all", ui.OutlineButton()) {
		g.confirmReset = true
	}
	buttons[0].Tooltip("reset", "Restore widget settings")
	if buttons[1].Button("close", "Close", ui.GhostButton()) {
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
	ui.Label(text, goi.LabelStyle{Text: ui.Theme.Accent, Ellipsis: true})
}

func (g *gallery) inputs(ui *goi.UI) {
	heading(ui, "01   /   Text field & button")
	submit := ui.TextField("title", "Name your signal...", &g.draft, goi.TextFieldOptions{Clearable: true, MaxLength: 60})
	name := strings.TrimSpace(g.draft)
	ui.Disabled(name == "", func(body *goi.UI) {
		if body.IconButton("apply", checkIcon, "Apply title", ui.PrimaryButton()) {
			submit = true
		}
	})
	if submit && name != "" {
		g.title, g.draft = name, ""
		ui.Focus("title")
	}
	if ui.State("title").Focused {
		ui.Label("Press Enter to apply", goi.LabelStyle{Text: ui.Theme.Muted})
	} else {
		ui.IconLabel(checkIcon, "Label: "+g.title, goi.LabelStyle{IconTint: ui.Theme.Accent, Ellipsis: true})
	}
	ui.Separator()

	heading(ui, "Checkbox & radio buttons")
	ui.Checkbox("grid", "Show canvas grid", &g.grid, goi.ChoiceStyle{CheckIcon: checkIcon})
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
	ui.Select("palette", "Pick a color", palettes, &g.palette, &g.pickerOpen, goi.SelectOptions{Mode: goi.SelectPopup, Searchable: true})
	ui.Separator()

	t := ui.Theme
	t.Accent = accents[g.palette]
	ui.WithTheme(t, func(body *goi.UI) {
		heading(body, "Slider & progress")
		body.Slider("level", &g.level, 0, 100, goi.SliderOptions{Step: 5, ShowTicks: true, ShowValue: true,
			Style:  goi.SliderStyle{ThumbHeight: 16, ThumbWidth: 16, ThumbRadius: 8},
			Format: func(n float32) string { return fmt.Sprintf("%.0f%%", n) },
		})
		body.Progress(g.level/100, goi.ProgressStyle{Height: 12, Radius: 6})
		body.Label("Range   /   Space switches handles")
		body.RangeSlider("range", &g.start, &g.end, 0, 100, goi.SliderOptions{Editable: true, Step: 1, SnapPoints: []float32{25, 50, 75}, ShowTicks: true})
	})
}
