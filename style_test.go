//go:build !sdl3

package goi

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/loissascha/goi/internal/render/software"
)

func TestTouchThemeRegions(t *testing.T) {
	base := Dark()
	base.RowHeight = 24
	base.Styles = &WidgetStyles{List: ListStyle{RowHeight: 20}, Button: ButtonStyle{Height: 58}}
	base.Regions = &Regions{"compact": func(local Theme) Theme {
		local.Height, local.Gap, local.FontSize, local.RowHeight = 26, 3, 10, 22
		return local
	}}
	touch := TouchTheme(base)
	local := touch.Region("compact").Region("compact")
	if touch.RowHeight != 48 || local.Height != 48 || local.RowHeight != 48 || local.Gap != 10 || local.FontSize != 17 ||
		local.Styles.List.RowHeight != 48 || local.Styles.Button.Height != 58 {
		t.Fatal("touch minimums or larger targets lost", local)
	}
	if base.Styles.List.RowHeight != 20 || base.Region("compact").RowHeight != 22 {
		t.Fatal("modified shared defaults")
	}
	base.RowHeight, base.Height = 0, 60
	if TouchTheme(base).rowHeight() != 60 {
		t.Fatal("inherited row height lost")
	}
	base.RowHeight = 54
	if TouchTheme(base).RowHeight != 54 {
		t.Fatal("larger row reduced")
	}
	if h, total := (ComboBoxOptions{}).size(&UI{Theme: base}, 3); h != 54 || total != 162 {
		t.Fatal("suggestion sizes", h, total)
	}
}

func TestRegionPanelGeometry(t *testing.T) {
	base := Dark()
	base.Header, base.Divider = base.Accent, base.Danger
	bar := DefaultTitleBar(base)
	if bar.Background != base.Header || bar.Divider != base.Divider {
		t.Fatal("title bar ignored palette")
	}
	base.Regions = &Regions{"sidebar": func(local Theme) Theme {
		local.Radius, local.Padding, local.Background = 12, 9, base.Accent
		return local
	}}
	var r *Renderer
	s, _ := widgetFrames(t, func(u *UI) {
		r = u.r
		u.Theme = base
		u.RegionPanel("sidebar", func(v *UI) { v.Button("item", "Item") })
	})
	if b := s.targets[0].box; b.X != 29 || b.Y != 29 {
		t.Fatal("region padding", b)
	}
	software.Rasterize(&r.commands.Frame)
	img := r.commands.Frame.Pixels
	if img.RGBAAt(20, 20) == color.RGBA(base.Accent) || img.RGBAAt(50, 22) != color.RGBA(base.Accent) {
		t.Fatal("region background or radius ignored")
	}
}

func BenchmarkDocumentTabs(b *testing.B) {
	tabs := []DocumentTab{{ID: "a", Label: "Pictures"}, {ID: "b", Label: "tmp"}}
	active := "a"
	_, draw := widgetFrames(b, func(u *UI) {
		u.Theme.Radius = 12
		u.DocumentTabs("tabs", tabs, &active)
	})
	b.ReportAllocs()
	for b.Loop() {
		draw()
	}
}

func TestDocumentTabCorners(t *testing.T) {
	tabs := []DocumentTab{{ID: "a"}, {ID: "b"}}
	active := "a"
	base := Dark()
	base.Radius = 12
	style := TabsStyle{Height: 40, SelectedBackground: Solid(base.Hover), HoverBackground: Solid(base.Hover)}
	var r *Renderer
	s, draw := widgetFrames(t, func(u *UI) {
		r = u.r
		u.Theme = base
		u.DocumentTabs("tabs", tabs, &active, DocumentTabsOptions{Style: style})
	})
	for _, tab := range tabs {
		active = tab.ID
		x, hover := 60, 300
		if active == "b" {
			x, hover = hover, x
		}
		s.motion(float32(hover), 40)
		draw()
		software.Rasterize(&r.commands.Frame)
		img := r.commands.Frame.Pixels
		for _, edge := range []int{20, 379} {
			for _, y := range []int{20, 59} {
				if img.RGBAAt(edge, y) != img.RGBAAt(10, y) {
					t.Errorf("active %s: painted outside corner at %d,%d", active, edge, y)
				}
			}
		}
		if img.RGBAAt(x, 21) != color.RGBA(base.Hover) || img.RGBAAt(hover, 21) != color.RGBA(base.Hover) || img.RGBAAt(x, 59) != color.RGBA(base.Accent) {
			t.Fatal("missing selection, hover or underline", active)
		}
	}
	style.Radius = -1
	draw()
	software.Rasterize(&r.commands.Frame)
	if r.commands.Frame.Pixels.RGBAAt(379, 59) != color.RGBA(base.Accent) {
		t.Fatal("square tab lost full-width underline")
	}
}

func TestSelectedCollectionCorners(t *testing.T) {
	base := Dark()
	base.Radius = 12
	base.Selection = base.Accent
	base.OnSelection = base.Background
	var selected Selection
	selected.Set("one")
	item := CollectionItem{ID: "one"}
	var r *Renderer
	var text Color
	widgetFrames(t, func(u *UI) {
		r = u.r
		u.Theme = base
		u.ListCollection("items", []CollectionItem{item}, &selected, 80)
		u.DataGrid("details", []GridColumn{{ID: "name", Width: 160, Layout: func(v *UI, _ GridCell) { text = v.Theme.Text }}},
			GridSource{Count: 1, Row: func(int) CollectionItem { return item }, Text: func(int, string) string { return "" }}, &selected, 100)
	})
	software.Rasterize(&r.commands.Frame)
	img := r.commands.Frame.Pixels
	if img.RGBAAt(20, 20) == color.RGBA(base.Selection) || img.RGBAAt(65, 22) != color.RGBA(base.Selection) || text != base.OnSelection {
		t.Fatal("selection ignored rounded bounds or foreground", text)
	}
}

func TestRegionSurfaces(t *testing.T) {
	var r *Renderer
	var draft string
	base := Dark()
	if base.PanelColor() == base.Surface {
		t.Fatal("panel and button have identical defaults")
	}
	base.Regions = &Regions{"custom": func(t Theme) Theme {
		t.Panel, t.Raised, t.Sunken = Color{R: 220, A: 255}, Color{G: 220, A: 255}, Color{B: 220, A: 255}
		t.Gap, t.Height = 0, 30
		return t
	}}
	s, _ := widgetFrames(t, func(u *UI) {
		r = u.r
		u.Theme = base
		u.Region("custom", func(v *UI) {
			v.Panel(PanelStyle{Padding: 5}, func(b *UI) {
				b.Button("inside", "")
				b.TextField("field", "", &draft)
			})
		})
		if u.Theme != base {
			t.Fatal("theme escaped region")
		}
		u.Button("outside", "")
	})
	if len(s.targets) != 3 || s.targets[0].id != "inside" || s.targets[2].box.Y != 98 {
		t.Fatal("region changed IDs or spacing", s.targets)
	}
	software.Rasterize(&r.commands.Frame)
	img := r.commands.Frame.Pixels
	local := base.Region("custom")
	for y, want := range map[int]Color{22: local.Panel, 40: local.Raised, 70: local.Sunken, 110: base.Surface} {
		if got := img.RGBAAt(60, y); got != color.RGBA(want) {
			t.Errorf("y=%d: %v want %v", y, got, want)
		}
	}
}

func TestScopedStylesAndTypography(t *testing.T) {
	var renderer *Renderer
	large := true
	s, draw := widgetFrames(t, func(u *UI) {
		renderer = u.r
		theme := u.Theme
		theme.Styles = &WidgetStyles{Button: ButtonStyle{Background: Solid(Color{G: 255, A: 255}), Height: 30}}
		u.WithTheme(theme, func(p *UI) {
			p.Panel(PanelStyle{}, func(b *UI) {
				if large {
					b.Label("A\nB\nC", LabelStyle{Wrap: true, MaxLines: 2, Height: 36, FontSize: 28, Ellipsis: true})
				}
				b.Button("local", "Small", ButtonStyle{FontSize: 12, Align: AlignCenter})
			})
		})
		u.Button("normal", "Normal")
	})
	if got := s.targets[0].box; got.Y != 100 || got.H != 30 || s.targets[1].box.H != 38 {
		t.Fatalf("wrap, height or scope leaked: %+v", s.targets)
	}
	software.Rasterize(&renderer.commands.Frame)
	img := renderer.commands.Frame.Pixels
	if img.RGBAAt(35, 110).G != 255 || img.RGBAAt(35, 150).G == 255 {
		t.Fatal("per-call override lost inherited fill or escaped scope")
	}
	if len(s.cache.sizes) != 2 || s.cache.sizes[28].glyphs['A'].texture == nil || s.cache.sizes[12].glyphs['S'].texture == nil {
		t.Fatal("panel drew with the wrong font sizes")
	}
	large = false
	draw()
	if s.cache.sizes[28] != nil || s.cache.sizes[12] == nil {
		t.Fatal("font cache did not release obsolete sizes")
	}
}

func TestDisabledRegionDropsQueuedActions(t *testing.T) {
	disabled, hit := false, false
	value := "start"
	s, draw := widgetFrames(t, func(u *UI) {
		u.Disabled(disabled, func(group *UI) {
			group.Panel(PanelStyle{}, func(p *UI) {
				c := p.Columns(2)
				hit = c[0].Button("ok", "OK")
				c[1].TextField("name", "", &value)
			})
			group.ScrollArea("area", 50, nil, func(child *UI) { child.Button("inside", "inside"); child.Space(100) })
		})
		u.Button("next", "next")
	})
	s.focus, s.capture = "name", "ok"
	s.send("ok", action{click: true})
	s.send("name", action{text: "!"})
	disabled = true
	draw()
	if hit || value != "start" || s.focus != "" || s.capture != "" || len(s.targets) != 1 || s.hit(45, 35) != "" {
		t.Fatalf("disabled region received input: %+v %q %v", s.targets, value, hit)
	}
	s.tab(false, 300)
	s.motion(45, 85)
	s.wheel(30)
	if s.focus != "next" || s.views[0].offset != 0 {
		t.Fatal("disabled group intercepted navigation")
	}
	disabled = false
	draw()
	if hit || value != "start" || s.hit(45, 35) != "ok" {
		t.Fatal("queued action replayed on re-enable")
	}
}

func TestStyledEditorAndSteps(t *testing.T) {
	text, notes := "", "keep"
	num, level := 1, float32(0)
	s, draw := widgetFrames(t, func(u *UI) {
		u.TextField("pass", "", &text, TextFieldOptions{Password: true, MaxLength: 3, Style: TextFieldStyle{FontSize: 20, Align: AlignRight}})
		u.TextArea("notes", "", &notes, 70, TextAreaOptions{ReadOnly: true})
		u.NumberField("count", &num, 0, 10, NumberFieldOptions{Step: 5, HideButtons: true})
		u.Slider("slider", &level, 0, 10, SliderOptions{Step: 2, ShowValue: true})
	})
	s.copyText = func(string) bool { t.Fatal("password copied"); return true }
	s.focus = "pass"
	s.send("pass", action{text: "ö日ñx"})
	s.send("pass", action{key: keySelectAll})
	s.send("pass", action{key: keyCopy})
	s.send("notes", action{text: "oops"})
	s.send("count", action{key: keyUp})
	s.send("slider", action{key: keyRight})
	draw()
	if text != "ö日ñ" || notes != "keep" || num != 6 || level != 2 || len(s.targets) != 4 {
		t.Fatalf("values %q %q %d %f", text, notes, num, level)
	}
	s.send("pass", action{text: "é"})
	draw()
	if text != "é" {
		t.Fatalf("password replacement: %q", text)
	}
}

func TestRichNavigationAndPopup(t *testing.T) {
	tab, row, choice := 0, 0, -1
	open := false
	s, draw := widgetFrames(t, func(u *UI) {
		u.TabItems("tabs", []Tab{{Label: "One", Width: Fixed(70)}, {Disabled: true}, {Label: "Three"}}, &tab)
		u.ListItems("list", []ListItem{{Label: "One"}, {Disabled: true}, {Label: "Three"}}, &row, 40, ListStyle{RowHeight: 20})
		u.Select("pick", "Choose", []string{"Mint", "Apricot", "Iris"}, &choice, &open, SelectOptions{Searchable: true, MaxVisibleItems: 2})
		u.Button("after", "after")
	})
	y := s.targets[3].box.Y
	s.send("tabs", action{key: keyRight})
	s.send("list", action{key: keyDown})
	s.button(35, 130, true)
	s.button(35, 130, false)
	draw()
	if tab != 2 || row != 2 || !open || !s.editing() || s.popup == nil || s.popup.box.H != 76 || s.targets[3].box.Y != y {
		t.Fatalf("navigation tab=%d list=%d popup=%+v", tab, row, s.popup)
	}
	s.send("pick", action{text: "riS"})
	s.send("pick", action{key: keyEnter})
	draw()
	if choice != 2 || open || s.editing() || s.popup != nil {
		t.Fatalf("filtered choice %d, open=%v", choice, open)
	}
}

func TestModalFocusAndDismiss(t *testing.T) {
	open := false
	s, draw := widgetFrames(t, func(u *UI) {
		u.Button("behind", "behind")
		u.Modal("dialog", &open, ModalOptions{Width: 260, Height: 160, DismissOutside: true}, func(m *UI) {
			m.Button("first", "first")
			m.Button("second", "second")
		})
	})
	s.focus = "behind"
	open = true
	draw()
	if s.focus != "first" || s.hit(22, 25) != "" || len(s.targets) != 2 {
		t.Fatalf("modal focus escaped: %s %+v", s.focus, s.targets)
	}
	s.tab(true, 300)
	if s.focus != "second" {
		t.Fatal("reverse tab escaped")
	}
	s.escape()
	draw()
	if open || s.focus != "behind" || s.hit(22, 25) != "behind" {
		t.Fatal("modal did not restore focus")
	}
	open = true
	draw()
	s.button(22, 25, true)
	s.button(22, 25, false)
	draw()
	if open || s.modalID != "" {
		t.Fatal("outside dismissal failed")
	}
}

func TestPickerOptions(t *testing.T) {
	c := Color{A: 100}
	date := time.Date(2024, 9, 2, 12, 0, 0, 0, time.UTC)
	month := date
	first := time.Sunday
	s, draw := widgetFrames(t, func(u *UI) {
		u.ColorPicker("c", &c, ColorPickerOptions{HideAlpha: true, EditHex: true})
		u.DatePicker("d", &date, &month, DatePickerOptions{FirstDay: &first, CellHeight: 20, Min: time.Date(2024, 9, 2, 0, 0, 0, 0, time.UTC)})
	})
	s.focus = "c/hex"
	s.send("c/hex", action{key: keySelectAll})
	s.send("c/hex", action{text: "#01abcd"})
	s.send("d", action{key: keyLeft})
	draw()
	if c != (Color{R: 1, G: 171, B: 205, A: 100}) || date.Day() != 2 {
		t.Fatalf("picker limits: %v %v", c, date)
	}
}

func TestTextAreaWrapBeforeScrollbar(t *testing.T) {
	value := strings.Repeat("W", 16)
	s, draw := widgetFrames(t, func(u *UI) {
		u.Theme.Styles = &WidgetStyles{Scrollbar: ScrollbarStyle{Width: 120}}
		u.TextArea("code", "", &value, 28, TextAreaOptions{LineHeight: 20})
	})
	if s.views[0].limit != 0 {
		t.Fatal("hidden scrollbar forced a second line")
	}
	value += "\nshort"
	draw()
	if s.views[0].limit != 40 {
		t.Fatalf("expected first line to wrap beside scrollbar, limit %v", s.views[0].limit)
	}
}

func TestNoWrapAndCustomScrollbar(t *testing.T) {
	value := strings.Repeat("long ", 40) + "\nshort\nend"
	s, draw := widgetFrames(t, func(u *UI) {
		u.Theme.Styles = &WidgetStyles{Scrollbar: ScrollbarStyle{Width: 24, Padding: 4}}
		u.TextArea("code", "", &value, 48, TextAreaOptions{NoWrap: true, LineNumbers: true, LineHeight: 20})
	})
	s.focus = "code"
	s.send("code", action{key: keyUp})
	s.send("code", action{key: keyUp})
	s.send("code", action{key: keyEnd})
	draw()
	if s.selection.cursor != strings.IndexByte(value, '\n') || s.selection.offset <= 0 || s.views[0].limit != 20 {
		t.Fatalf("no-wrap layout: %+v, limit %v", s.selection, s.views[0].limit)
	}
	s.button(358, 28, true)
	if s.scrollDrag != "code" {
		t.Fatal("custom scrollbar did not capture its full track")
	}
	s.button(358, 28, false)
	s.send("code", action{key: keyHome})
	draw()
	if s.selection.cursor != 0 || s.selection.offset != 0 {
		t.Fatal("Home did not reveal first column")
	}
}
