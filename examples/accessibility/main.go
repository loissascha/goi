// Command accessibility is a keyboard-only walkthrough of a mock export.
package main

import (
	"flag"
	"fmt"
	"log"

	"github.com/loissascha/goi"
)

func main() {
	reader := flag.Bool("screen-reader", goi.Backend == "goiweb" || goi.Backend == "goiios" || goi.Backend == "goiandroid", "Expose the preview to screen readers")
	flag.Parse()
	standard, contrast := goi.Dark(), goi.HighContrast()
	var prefs goi.AccessibilityOptions
	var high, confirm, metadata bool
	name := "Mountain lake"
	notes := "Photo: Mountain lake\nLocation: Alpine trail"
	quality := float32(85)
	format := 0
	preset := 0
	presets := []string{"Web", "Print"}
	var saved string
	formats := []string{"JPEG", "PNG"}
	status := "Preview only. No files are written."
	err := goi.Run(goi.Options{
		Title: "Export preview", Width: 650, Height: 720, MinWidth: 420, MinHeight: 350,
		Theme: &standard, OnDemand: true, ScreenReader: *reader,
	}, func(u *goi.UI) {
		if high {
			u.Theme = contrast
			_ = u.DrawRect(goi.Rect{W: u.Width, H: u.Height}, contrast.Background)
		}
		u.SetAccessibility(prefs)
		u.MenuBar("file", []goi.MenuItem{{Label: "File", Submenu: []goi.MenuItem{
			{Label: "New document", Action: func() { name, notes, metadata = "", "", true; status = "New document" }},
			{Label: "Review export", Action: func() { confirm = true }},
		}}})
		u.Label("Export preview", u.HeadingStyle())
		u.Label("Tab or Shift+Tab to move. Space toggles a choice. Arrows adjust settings.", goi.LabelStyle{Wrap: true})
		if u.Checkbox("contrast", "High contrast", &high) {
			u.RequestRedraw()
		}
		u.Checkbox("motion", "Reduce motion", &prefs.ReducedMotion)
		u.Checkbox("focus", "Show focus after pointer clicks", &prefs.AlwaysShowFocus)
		u.Separator()
		title := u.Split(goi.Fixed(92), goi.Flex(1))
		title[0].Label("Image title")
		title[1].TextField("title", "Untitled", &name)
		title[1].Describe("title", goi.Accessible{Name: "Image title"})
		u.Tabs("format", formats, &format)
		u.Describe("format", goi.Accessible{Name: "Image format", Description: "Left and Right switch between JPEG and PNG."})
		if u.ListView("preset", presets, &preset, 76) {
			quality = []float32{85, 100}[preset]
		}
		u.Disabled(format != 0, func(p *goi.UI) {
			caption := fmt.Sprintf("JPEG quality: %.0f%%", quality)
			if format != 0 {
				caption = "JPEG quality is unavailable for PNG"
			}
			p.Label(caption, p.CaptionStyle())
			p.Slider("quality", &quality, 1, 100, goi.SliderOptions{Step: 1})
			p.Describe("quality", goi.Accessible{Name: "JPEG quality"})
		})
		u.Checkbox("metadata", "Include notes", &metadata)
		u.Disabled(!metadata, func(p *goi.UI) {
			p.TextArea("notes", "Notes", &notes, 86, goi.TextAreaOptions{Indent: 2})
			p.Describe("notes", goi.Accessible{Description: "Tab indents. Press Escape then Tab to leave."})
		})
		u.Label("In notes: Tab indents. Press Esc, then Tab to leave.", u.CaptionStyle())
		row := u.Columns(2)
		row[0].Spinner("Activity preview")
		if row[1].Button("review", "Review export", u.PrimaryButton()) {
			confirm = true
		}
		u.Label(status, goi.LabelStyle{Wrap: true})
		u.Modal("reviewDialog", &confirm, goi.ModalOptions{Width: 400, Height: 250}, func(m *goi.UI) {
			m.Label("Review export", m.HeadingStyle())
			m.Label(name, goi.LabelStyle{Ellipsis: true})
			m.Label(formats[format] + "  •  Preview only")
			buttons := m.Columns(2)
			if buttons[0].Button("cancel", "Cancel") {
				m.CloseModal()
			}
			if buttons[1].Button("approve", "Approve", m.PrimaryButton()) {
				saved = fmt.Sprintf("%s · %s · %s", name, presets[preset], formats[format])
				if metadata {
					saved += "\n" + notes
				}
				status = "Approved " + formats[format] + " preview. Saved in memory: " + saved
				m.CloseModal()
			}
		})
	})
	if err != nil {
		log.Fatal(err)
	}
}
