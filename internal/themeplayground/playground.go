// Package themeplayground implements the goi-theme command and example.
package themeplayground

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/icons"
	"github.com/loissascha/goi/theme"
)

//go:embed harbor.toml
var harbor string

//go:embed paper.toml
var paper string

type playground struct {
	browser                       iconBrowser
	doc                           theme.Document
	preview                       goi.Theme
	source, name, region, message string
	invalid                       error
	tab, place, page              int
	search                        string
	enabled, hidden, dialog       bool
	zoom                          float32
}

func (p *playground) edit(source string) {
	p.source, p.message = source, ""
	d, err := theme.Decode([]byte(source))
	if err == nil {
		var t goi.Theme
		t, err = d.Resolve()
		if err == nil {
			if d.Icons != p.doc.Icons {
				p.browser.recommend(d.Icons)
			}
			p.doc, p.preview = d, t
		}
	}
	p.invalid = err
}

func (p *playground) load() error {
	path, err := theme.Path(p.name)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	p.edit(string(data))
	if p.invalid != nil {
		p.tab = 2
	} else if p.browser.set != nil && p.browser.set.Name() != p.doc.Icons {
		p.browser.recommend(p.doc.Icons)
	}
	return p.invalid
}

// Save a new copy only. Never truncate a hand-written theme or change the
// user's global selection just because they are experimenting.
func (p *playground) save() error {
	if p.invalid != nil {
		return p.invalid
	}
	path, err := theme.Path(p.name)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(p.source)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
		return err
	}
	p.message = fmt.Sprintf("Saved %s. Select with theme = %q in %s", path, p.name, filepath.Join(filepath.Dir(filepath.Dir(path)), "appearance.toml"))
	return nil
}

func (p *playground) controls(u *goi.UI) {
	u.Label("Theme playground", u.HeadingStyle())
	presets := u.Columns(3)
	if presets[0].Button("harbor", "Harbor") {
		p.edit(harbor)
	}
	if presets[1].Button("paper", "Paper") {
		p.edit(paper)
	}
	if presets[2].Button("contrast", "High contrast") {
		p.edit("base = \"high-contrast\"\n")
	}
	if u.Form("theme-files", func(f *goi.UI) {
		files := f.Split(goi.Flex(1), goi.Fixed(68), goi.Fixed(108))
		files[0].TextField("name", "Theme name", &p.name)
		files[1].SubmitButton("load", "Load")
		if files[2].Button("save", "Save copy", f.PrimaryButton()) {
			if err := p.save(); err != nil {
				p.message = err.Error()
			}
		}
	}) {
		if err := p.load(); err != nil {
			p.message = err.Error()
		}
	}
	u.Tabs("tools", []string{"Colors", "Metrics", "TOML", "Icons"}, &p.tab)
	h := max(180, u.AvailableHeight()-106)
	if p.tab == 2 {
		if u.TextArea("source", "base = \"dark\"", &p.source, h, goi.TextAreaOptions{LineNumbers: true, Indent: 2}) {
			p.edit(p.source)
		}
	} else if p.tab == 3 && p.invalid == nil {
		p.browser.controls(u, p)
	} else if p.invalid == nil {
		u.TextField("region", "Region name · blank edits whole theme", &p.region)
		u.ScrollArea("properties", h-u.Theme.Height-u.Theme.Gap, nil, p.properties)
	}
	switch {
	case p.invalid != nil:
		u.Label("Preview paused. Fix TOML: "+p.invalid.Error(), goi.LabelStyle{Text: u.Theme.Danger, Wrap: true})
	case p.message != "":
		u.Label(p.message, goi.LabelStyle{Wrap: true})
	default:
		u.Label("Try sidebar, toolbar, content or statusbar. Visual edits reformat TOML and remove comments. Save copy uses a new name.", goi.LabelStyle{Text: u.Theme.Muted, Wrap: true, Height: 22})
	}
}

func (p *playground) properties(u *goi.UI) {
	o, t := p.doc.Overrides, p.preview
	if p.region != "" {
		o, t = p.doc.Regions[p.region], t.Region(p.region)
	}
	t = t.ResolvedColors()
	changed := false
	if p.tab == 0 {
		for _, item := range []struct {
			name string
			c    goi.Color
		}{
			{"background", t.Background}, {"surface", t.Surface}, {"panel", t.PanelColor()},
			{"raised", t.Raised}, {"sunken", t.Sunken}, {"hover", t.Hover}, {"accent", t.Accent},
			{"on-accent", t.OnAccent}, {"text", t.Text}, {"muted", t.Muted}, {"disabled", t.Disabled},
			{"selection", t.Selection}, {"on-selection", t.OnSelection}, {"focus", t.Focus},
			{"border", t.Border}, {"divider", t.Divider}, {"overlay", t.Overlay},
			{"header", t.Header}, {"sidebar", t.Sidebar}, {"success", t.Success},
			{"warning", t.Warning}, {"danger", t.Danger},
		} {
			row := u.Split(goi.Fixed(112), goi.Flex(1), goi.Fixed(62))
			row[0].Label(item.name)
			if row[1].ColorPicker("color/"+item.name, &item.c, goi.ColorPickerOptions{Mode: goi.ColorPickerCompact, EditHex: true, HideAlpha: true}) {
				if o.Colors == nil {
					o.Colors = make(map[string]string)
				}
				o.Colors[item.name] = goi.Hex(item.c)
				changed = true
			}
			if _, ok := o.Colors[item.name]; ok && row[2].Button("clear/"+item.name, "Reset", u.GhostButton()) {
				delete(o.Colors, item.name)
				changed = true
			}
		}
	} else {
		if t.RowHeight == 0 {
			t.RowHeight = t.Height
		}
		for _, item := range []struct {
			name        string
			n, min, max float32
		}{
			{"height", t.Height, 16, 72}, {"row-height", t.RowHeight, 16, 72}, {"font-size", t.FontSize, 8, 36},
			{"padding", t.Padding, 0, 48}, {"gap", t.Gap, 0, 32}, {"radius", t.Radius, 0, 32}, {"border-width", t.BorderWidth, 0, 8},
		} {
			row := u.Split(goi.Fixed(94), goi.Flex(1), goi.Fixed(67), goi.Fixed(62))
			row[0].Label(item.name)
			// A narrow slider range makes common adjustments precise. Keep the
			// full file range editable without clamping values on idle frames.
			n := min(item.max, max(item.min, item.n))
			sliding := row[1].Slider("metric/"+item.name, &n, item.min, item.max, goi.SliderOptions{Step: 1})
			if sliding {
				item.n = n
			}
			low, high := theme.MetricRange(item.name)
			typed := row[2].FloatField("number/"+item.name, &item.n, low, high, goi.FloatFieldOptions{
				HideButtons: true, Style: goi.TextFieldStyle{Padding: 5},
			})
			if typed || sliding {
				if o.Metrics == nil {
					o.Metrics = make(map[string]float64)
				}
				// Preserve the short decimal spelling of a float32 in TOML.
				text := strconv.FormatFloat(float64(item.n), 'f', -1, 32)
				o.Metrics[item.name], _ = strconv.ParseFloat(text, 64)
				changed = true
			}
			if _, ok := o.Metrics[item.name]; ok && row[3].Button("clear/"+item.name, "Reset", u.GhostButton()) {
				delete(o.Metrics, item.name)
				changed = true
			}
		}
	}
	if !changed {
		return
	}
	if p.region == "" {
		p.doc.Overrides = o
	} else {
		if p.doc.Regions == nil {
			p.doc.Regions = make(map[string]theme.Overrides)
		}
		p.doc.Regions[p.region] = o
	}
	data, err := p.doc.Marshal()
	if err != nil {
		p.message = err.Error()
		return
	}
	p.edit(string(data))
}

func (p *playground) sample(u *goi.UI) {
	u.RegionPanel("toolbar", func(v *goi.UI) {
		bar := v.Split(goi.Flex(1), goi.Fixed(120))
		bar[0].TextField("search", "Search library", &p.search)
		if bar[1].Button("new", "New folder", v.PrimaryButton()) {
			p.dialog = true
		}
	})
	cols := u.Split(goi.Flex(1), goi.Flex(2))
	cols[0].RegionPanel("sidebar", func(v *goi.UI) {
		v.Label("Places", v.HeadingStyle())
		v.ListView("places", []string{"Home", "Documents", "Pictures", "Music", "Downloads", "Trash"}, &p.place, 230)
	})
	cols[1].RegionPanel("content", func(v *goi.UI) {
		v.Tabs("view", []string{"Display", "Details"}, &p.page)
		v.Panel(goi.PanelStyle{Padding: v.Theme.Padding, Radius: v.Theme.Radius}, func(b *goi.UI) {
			if p.page == 1 {
				b.Label("Ready", goi.LabelStyle{Text: b.Theme.Success})
				b.Label("Low disk space", goi.LabelStyle{Text: b.Theme.Warning})
				b.Label("Access denied", b.ErrorStyle())
				b.Progress(.73)
				return
			}
			b.Toggle("images", "Show previews", &p.enabled)
			b.Checkbox("hidden", "Hidden files", &p.hidden)
			b.Slider("zoom", &p.zoom, 0, 1)
			b.Separator()
			b.Button("default", "Default button")
			b.Disabled(true, func(d *goi.UI) { d.Button("disabled", "Disabled") })
		})
	})
	u.RegionPanel("statusbar", func(v *goi.UI) {
		v.Label(fmt.Sprintf("6 places    /    Zoom %.0f%%", p.zoom*100))
	})
	u.Modal("dialog", &p.dialog, goi.ModalOptions{DismissOutside: true}, func(v *goi.UI) {
		v.Label("New folder", v.HeadingStyle())
		v.Label("Sample dialog · no files will change.")
		if v.Button("close", "Close", v.PrimaryButton()) {
			v.CloseModal()
		}
	})
}

func (p *playground) frame(u *goi.UI) {
	cols := u.Split(goi.Fixed(398), goi.Flex(1))
	p.controls(cols[0])
	v := cols[1]
	if p.tab == 3 && p.invalid == nil && p.browser.set != nil {
		v.Label("Icon browser", v.HeadingStyle())
		v.WithTheme(p.preview, p.browser.preview)
		return
	}
	v.Label("Live preview", v.HeadingStyle())
	h := max(300, v.AvailableHeight())
	v.WithTheme(p.preview, func(b *goi.UI) {
		b.Panel(goi.PanelStyle{Background: goi.Solid(b.Theme.Background), MinHeight: h, Padding: b.Theme.Padding}, func(c *goi.UI) {
			c.ScrollArea("preview", max(100, h-2*c.Theme.Padding), nil, p.sample)
		})
	})
}

// Run starts the desktop theme editor.
func Run() {
	p := playground{name: "My theme", enabled: true, zoom: .65}
	p.browser.init()
	p.edit(harbor)
	if len(os.Args) > 1 && os.Args[1] == "-icons" {
		if len(os.Args) != 3 {
			log.Fatal("usage: goi-theme -icons DIRECTORY")
		}
		local, err := icons.FromDir(os.Args[2])
		if err != nil {
			log.Fatal(err)
		}
		p.browser.local = local
		p.browser.index = len(p.browser.sets)
		p.browser.sets = append(p.browser.sets, "Local: "+local.Name())
		p.browser.selectSet()
		p.tab = 3
	} else if len(os.Args) > 1 {
		p.name = os.Args[1]
		if err := p.load(); err != nil {
			p.message = err.Error()
		}
	}
	t := goi.Dark()
	t.Height, t.FontSize = 32, 14
	var stop func()
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	if err := goi.Run(goi.Options{Title: "Goi theme playground", Width: 1180, Height: 790, MinWidth: 960, MinHeight: 540, Theme: &t}, func(u *goi.UI) {
		if stop == nil {
			stop = p.browser.system.Watch(u.Waker())
		}
		p.frame(u)
	}); err != nil {
		log.Fatal(err)
	}
}
