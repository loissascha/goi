// Command windows shares one postcard between an editor and a live preview.
package main

import (
	"flag"
	"log"

	"github.com/loissascha/goi"
)

type postcard struct {
	title, caption string
	size           float32
	palette        int
	boat           bool
}

func original() postcard {
	return postcard{"PORTOFINO", "Italian Riviera   /   44° N  9° E", 68, 0, true}
}

func rgb(r, g, b uint8) goi.Color { return goi.Color{R: r, G: g, B: b, A: 255} }

var palettes = []struct {
	name               string
	sky, sun, sea, ink goi.Color
}{
	{"Apricot", rgb(255, 164, 112), rgb(255, 228, 148), rgb(36, 149, 151), rgb(22, 56, 76)},
	{"Lagoon", rgb(126, 213, 208), rgb(255, 248, 188), rgb(44, 131, 171), rgb(21, 54, 91)},
	{"Rose", rgb(246, 139, 151), rgb(255, 214, 162), rgb(145, 101, 154), rgb(64, 42, 87)},
	{"Midnight", rgb(68, 82, 155), rgb(255, 238, 199), rgb(46, 122, 161), rgb(22, 30, 65)},
}

func main() {
	renderer := flag.String("renderer", "", "renderer (software, gles or metal)")
	flag.Parse()
	card := original()
	opts := goi.Options{Renderer: *renderer, OnDemand: true, Height: 620, MinHeight: 420}
	if !goi.SupportsMultiWindow {
		opts.Title = "Postcard editor + preview • Goi"
		opts.Width, opts.MinWidth, opts.MinHeight = 1060, 780, 560
		if err := goi.Run(opts, func(u *goi.UI) {
			cols := u.Split(goi.Fixed(320), goi.Flex(1))
			before := card
			card.edit(cols[0])
			card.preview(cols[1])
			if card != before {
				u.RequestRedraw()
			}
		}); err != nil {
			log.Fatal(err)
		}
		return
	}

	group := goi.NewWindowGroup()
	var open func(string)
	open = func(id string) {
		o := opts
		peer, draw := "preview", card.edit
		o.Title, o.Width, o.MinWidth = "Postcard editor • Goi", 380, 340
		if id == "preview" {
			peer, draw = "editor", card.preview
			o.Title, o.Width, o.MinWidth = "Live postcard preview • Goi", 700, 400
		} else {
			o.MinHeight = 600
		}
		group.Open(id, o, func(u *goi.UI) {
			if group.IsOpen(peer) {
				if u.Button("peer", "Close "+peer) {
					group.Close(peer)
				}
			} else if u.Button("peer", "Reopen "+peer) {
				open(peer)
			}
			// Callbacks run serially. Both methods edit the same card, which
			// outlives either window. Wake both views only on a document change.
			before := card
			draw(u)
			if card != before {
				group.RequestRedraw("")
			}
		})
	}
	open("editor")
	open("preview")
	if err := group.Run(); err != nil {
		log.Fatal(err)
	}
}

func header(u *goi.UI, title string) {
	if !goi.SupportsMultiWindow {
		u.Label(title, u.HeadingStyle())
		return
	}
	row := u.Split(goi.Flex(1), goi.Fixed(100))
	row[0].Label(title, u.HeadingStyle())
	status, color := "Unfocused", u.Theme.Muted
	if u.Window().State().Focused {
		status, color = "Focused", u.Theme.Accent
	}
	row[1].Label(status, goi.LabelStyle{Text: color, Align: goi.AlignRight})
}

func (c *postcard) edit(u *goi.UI) {
	header(u, "Postcard editor")
	u.Label("Destination")
	u.TextField("title", "Destination", &c.title, goi.TextFieldOptions{MaxLength: 32})
	u.Label("Caption")
	u.TextField("caption", "A note from the coast", &c.caption, goi.TextFieldOptions{MaxLength: 60})
	u.Label("Title size")
	u.Slider("size", &c.size, 32, 90, goi.SliderOptions{Step: 1, ShowValue: true})
	u.Label("Palette   /   " + palettes[c.palette].name)
	swatches := u.Columns(len(palettes))
	for i, p := range palettes {
		if swatches[i].ColorSwatch(p.name, p.sky) {
			c.palette = i
		}
	}
	u.Checkbox("boat", "Show sailboat", &c.boat)
	if u.Button("reset", "Reset postcard") {
		*c = original()
	}
}

func (c *postcard) preview(u *goi.UI) {
	header(u, "Live preview")
	if u.Button("cycle", "Next palette   /   "+palettes[(c.palette+1)%len(palettes)].name) {
		c.palette = (c.palette + 1) % len(palettes)
	}
	u.Canvas(max(200, u.AvailableHeight()), func(_ *goi.Renderer, b goi.Rect) error {
		return c.paint(u, b)
	})
}

func (c *postcard) paint(u *goi.UI, b goi.Rect) error {
	p := palettes[c.palette]
	paper := rgb(255, 248, 227)
	// Fit a 600 × 440 print into the canvas, preserving its margins.
	s := min(b.W/600, b.H/440)
	x, y := b.X+(b.W-600*s)/2, b.Y+(b.H-440*s)/2
	rect := func(left, top, w, h float32) goi.Rect {
		return goi.Rect{X: x + left*s, Y: y + top*s, W: w * s, H: h * s}
	}
	if err := u.DrawRect(rect(0, 0, 600, 440), paper); err != nil {
		return err
	}
	if err := u.DrawRect(rect(16, 16, 568, 300), p.sky); err != nil {
		return err
	}
	if err := u.DrawCircle(goi.Point{X: x + 368*s, Y: y + 149*s}, 91*s, p.sun); err != nil {
		return err
	}
	if err := u.DrawRect(rect(16, 196, 568, 120), p.sea); err != nil {
		return err
	}
	for i, w := range []float32{152, 100, 124, 72, 90, 45, 28} {
		if err := u.DrawRect(rect(368-w/2+float32(i%2)*10, 201+float32(i)*13, w, 5), p.sun, 2*s); err != nil {
			return err
		}
	}
	view := goi.Transform{}.Scale(s, s).Translate(x, y)
	polygon := func(color goi.Color, points ...goi.Point) error {
		var path goi.Path
		path.MoveTo(points[0])
		for _, point := range points[1:] {
			path.LineTo(point)
		}
		path.Close()
		return u.FillPath(&path, color, view)
	}
	pt := func(x, y float32) goi.Point { return goi.Point{X: x, Y: y} }
	if err := polygon(p.ink, pt(16, 78), pt(92, 123), pt(137, 131), pt(223, 196), pt(16, 196)); err != nil {
		return err
	}
	if err := polygon(p.ink, pt(584, 114), pt(516, 169), pt(444, 196), pt(584, 196)); err != nil {
		return err
	}
	if c.boat {
		if err := polygon(paper, pt(204, 126), pt(204, 248), pt(129, 248)); err != nil {
			return err
		}
		if err := polygon(p.sun, pt(211, 157), pt(211, 248), pt(255, 248)); err != nil {
			return err
		}
		if err := polygon(p.ink, pt(114, 255), pt(270, 255), pt(244, 273), pt(134, 273)); err != nil {
			return err
		}
	}
	text := func(value string, top, height, size float32) error {
		style := goi.LabelStyle{Text: p.ink, FontSize: size * s, Align: goi.AlignCenter, Ellipsis: true}
		return u.DrawText(value, rect(16, top, 568, height), style)
	}
	if err := text(c.title, 317, 87, c.size); err != nil {
		return err
	}
	return text(c.caption, 402, 25, 18)
}
