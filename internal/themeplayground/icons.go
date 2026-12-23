package themeplayground

import (
	"slices"
	"strings"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/icons"
)

type iconBrowser struct {
	sets        []string
	system, set *icons.Set
	index       int
	open, mono  bool
	filter      string
	items       []goi.CollectionItem
	selection   goi.Selection
}

func (b *iconBrowser) init() {
	b.system = icons.System()
	b.set = b.system
	b.sets = append([]string{"system", "lucide"}, icons.Themes()...)
	b.search()
}

func (b *iconBrowser) search() {
	b.items = b.items[:0]
	filter := strings.ToLower(b.filter)
	for _, name := range icons.Names() {
		if strings.Contains(string(name), filter) {
			b.items = append(b.items, goi.CollectionItem{ID: string(name), Label: string(name)})
		}
	}
}

// Select the recommendation when opening a document, while allowing a
// different collection to be auditioned without changing the saved theme.
func (b *iconBrowser) recommend(name string) {
	if b.system == nil {
		return
	}
	b.index = max(0, slices.Index(b.sets, name))
	b.selectSet()
}

func (b *iconBrowser) selectSet() {
	b.set = b.system
	if b.index > 0 {
		b.set = icons.Open(b.sets[b.index])
	}
}

func (b *iconBrowser) controls(u *goi.UI, p *playground) {
	if b.set == nil {
		return
	}
	u.Label("Preview collection")
	if u.Select("icon-set", "Choose icons", b.sets, &b.index, &b.open, goi.SelectOptions{Mode: goi.SelectPopup}) {
		b.selectSet()
	}
	u.TextField("icon-filter", "Search icon names", &b.filter, goi.TextFieldOptions{Clearable: true})
	if u.State("icon-filter").Changed {
		b.search()
	}
	u.Checkbox("mono", "Monochrome", &b.mono)
	u.Label("16, 32 and 48 logical pixels · actual source at right", goi.LabelStyle{Wrap: true, Text: u.Theme.Muted, Height: 22})
	recommendation := p.doc.Icons
	if recommendation == "" {
		recommendation = "User default"
	} else if !slices.Contains(b.sets, recommendation) {
		recommendation += " (unavailable)"
	}
	u.Label("Theme recommends: "+recommendation, goi.LabelStyle{Ellipsis: true})
	cols := u.Columns(2)
	set, reset := cols[0].Button("recommend", "Recommend set"), cols[1].Button("reset-set", "Clear recommendation")
	if set || reset {
		doc := p.doc
		doc.Icons = ""
		if set {
			doc.Icons = b.set.Name()
		}
		data, err := doc.Marshal()
		if err != nil {
			p.message = err.Error()
			return
		}
		p.edit(string(data))
	}
}

func (b *iconBrowser) preview(u *goi.UI) {
	if len(b.items) == 0 {
		u.Label("No matching icons")
		return
	}
	mode := goi.IconAuto
	if b.mono {
		mode = goi.IconMonochrome
	}
	u.ListCollection("icons", b.items, &b.selection, u.AvailableHeight(), goi.CollectionOptions{
		Style: goi.ListStyle{RowHeight: 64},
		Layout: func(row *goi.UI, c goi.CollectionCell) {
			parts := row.Split(goi.Fixed(24), goi.Fixed(40), goi.Fixed(56), goi.Flex(2), goi.Flex(1))
			source := ""
			for j, size := range []int{16, 32, 48} {
				r := b.set.Preview(icons.Request{Name: icons.Name(c.Item.ID), Size: size, Scale: row.Scale()}, row.Waker())
				parts[j].Space((64 - float32(size)) / 2)
				parts[j].Icon(r.Icon, float32(size), goi.IconStyle{Mode: mode, Tint: c.Text, Align: goi.AlignCenter})
				if source == "" {
					source = r.Source
				} else if source != r.Source && source != "Loading…" {
					source = "Mixed"
				}
				if r.Pending {
					source = "Loading…"
				}
			}
			parts[3].Label(c.Item.Label, goi.LabelStyle{Height: 64, Ellipsis: true, Text: c.Text})
			parts[4].Label(source, goi.LabelStyle{Height: 64, Ellipsis: true, Text: c.Text})
		},
	})
}
