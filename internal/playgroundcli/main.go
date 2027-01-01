// Command goi-playground previews Go layout snippets with real Goi widgets.
package playgroundcli

import (
	"fmt"
	"go/scanner"
	"go/token"
	"log"
	"strconv"
	"strings"

	"github.com/loissascha/goi"
	"golang.org/x/image/font/gofont/gomono"
)

func Main() {
	a := newPlayground()
	if err := goi.Run(goi.Options{Title: "Goi Playground", Width: 1280, Height: 800, MinWidth: 920, MinHeight: 480, OnDemand: true}, a.frame); err != nil {
		log.Fatal(err)
	}
}

type draft struct {
	source string
	live   *program
	err    error
	spans  []goi.TextSpan
}

func (d *draft) update() {
	p, err := compile(d.source, d.live)
	d.err = err
	if err == nil {
		d.live = p
	}
	theme := goi.Dark()
	d.spans = d.spans[:0]
	f := token.NewFileSet().AddFile("", -1, len(d.source))
	var s scanner.Scanner
	s.Init(f, []byte(d.source), func(token.Position, string) {}, scanner.ScanComments)
	problem, _ := err.(diagnostic)
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && lit == "\n" {
			continue
		}
		start := f.Offset(pos)
		if lit == "" {
			lit = tok.String()
		}
		span := goi.TextSpan{Start: start, End: min(len(d.source), start+len(lit))}
		switch {
		case tok == token.COMMENT:
			span.Text = theme.Muted
		case tok == token.STRING:
			span.Text = theme.Success
		case tok == token.INT || tok == token.FLOAT:
			span.Text = theme.Warning
		case tok.IsKeyword() || lit == "goi" || lit == "u":
			span.Text = theme.Accent
		}
		if f.PositionFor(pos, false).Line == problem.line {
			span.Underline = theme.Danger
		}
		if span.Text.A != 0 || span.Underline.A != 0 {
			d.spans = append(d.spans, span)
		}
	}
}

type playground struct {
	mono                           *goi.Typeface
	drafts                         [len(examples)]draft
	selected, theme, width, height int
	fraction                       float32
	fit, open, themeOpen           bool
	scroll                         goi.ScrollState
}

func newPlayground() *playground {
	mono, err := goi.NewTypeface("Go Mono", gomono.TTF)
	if err != nil {
		panic(err)
	}
	a := &playground{mono: mono, fraction: .44, fit: true, width: 640, height: 480}
	for i, src := range examples {
		a.drafts[i].source = src
	}
	return a
}

func (a *playground) frame(u *goi.UI) {
	u.Theme = goi.Dark()
	u.Theme.Height = 34
	menu := u.Split(goi.Fixed(190), goi.Flex(1), goi.Fixed(150), goi.Fixed(130))
	menu[0].Label("Goi Playground", u.HeadingStyle())
	menu[1].Tabs("examples", titles, &a.selected)
	menu[2].Select("theme", "Theme", []string{"Dark", "Light", "Touch"}, &a.theme, &a.themeOpen, goi.SelectOptions{Mode: goi.SelectPopup})
	d := &a.drafts[a.selected]
	if menu[3].Button("reset", "Reset state") && d.live != nil {
		for _, v := range d.live.vars {
			*v = variable{kind: v.kind}
		}
	}
	if d.live == nil && d.err == nil {
		d.update()
	}
	h := u.AvailableHeight()
	sides := u.Splitter("divider", &a.fraction, h, goi.SplitterOptions{MinLeft: 305, MinRight: 548, ResetFraction: .44})
	left, right := sides[0], sides[1]
	left.Label("Layout code", left.HeadingStyle())
	key := strconv.Itoa(a.selected)
	editor := left.Theme
	editor.Typeface = a.mono
	editor.FontSize = 14
	left.WithTheme(editor, func(left *goi.UI) {
		if left.TextArea("code/"+key, "Try u.Label(\"Hello\")", &d.source, left.AvailableHeight()-54,
			goi.TextAreaOptions{Spans: d.spans, LineNumbers: true, NoWrap: true, Indent: 4, MaxLength: maxSource}) {
			d.update()
			u.RequestRedraw()
		}
	})
	if d.err != nil {
		left.Label(d.err.Error(), goi.LabelStyle{Text: u.Theme.Danger, Wrap: true, MaxLines: 2})
	} else {
		left.Label("Live   ·   Drag the divider to resize the preview", goi.LabelStyle{Text: u.Theme.Accent, Ellipsis: true})
	}
	a.preview(right, d, key)
}

func (a *playground) preview(u *goi.UI, d *draft, key string) {
	bar := u.Split(goi.Flex(1), goi.Fixed(124), goi.Fixed(124), goi.Fixed(58), goi.Fixed(100))
	title := "Preview"
	if d.err != nil {
		title = "Last valid"
	}
	bar[0].Label(title, u.HeadingStyle())
	opts := goi.NumberFieldOptions{DragSpeed: 1, HideButtons: true, Prefix: "W", Style: goi.TextFieldStyle{Padding: 6}}
	if bar[1].NumberField("width", &a.width, 64, 4096, opts) {
		a.fit = false
	}
	opts.Prefix = "H"
	if bar[2].NumberField("height", &a.height, 64, 4096, opts) {
		a.fit = false
	}
	if bar[3].Button("fit", "Fit") {
		a.fit = true
	}
	preset := -1
	if bar[4].Select("sizes", "Presets", []string{"Phone", "Tablet", "Desktop", "TV"}, &preset, &a.open, goi.SelectOptions{Mode: goi.SelectPopup}) {
		size := [...][2]int{{390, 844}, {768, 1024}, {1280, 800}, {1920, 1080}}[preset]
		a.width, a.height, a.fit = size[0], size[1], false
		u.RequestRedraw()
	}
	view := u.SplitVertical(goi.Flex(1), goi.Fixed(108))
	w, h := view[0].AvailableWidth(), view[0].AvailableHeight()
	if a.fit {
		if a.width != int(w) || a.height != int(h) {
			u.RequestRedraw()
		}
		a.width, a.height = int(w), int(h)
	}
	theme := goi.Dark()
	switch a.theme {
	case 1:
		theme = goi.Light()
	case 2:
		theme = goi.TouchTheme(theme)
	}
	layout := func(body *goi.UI) {
		body.Box(goi.BoxStyle{Width: float32(a.width), Height: float32(a.height)}, func(box *goi.UI) {
			box.WithTheme(theme, func(root *goi.UI) {
				root.Panel(goi.PanelStyle{Background: goi.Solid(theme.Background), BorderWidth: 1, BorderColor: u.Theme.Muted, Padding: theme.Padding, MinHeight: float32(a.height)}, func(inner *goi.UI) {
					if d.live != nil {
						inner.Scope("preview/"+key, d.live.draw)
					}
				})
			})
		})
	}
	if a.fit {
		layout(view[0])
	} else {
		view[0].ScrollArea2D("viewport", h, float32(a.width), &a.scroll, layout)
	}
	view[1].ScrollArea("measurements", view[1].AvailableHeight(), nil, func(info *goi.UI) {
		info.Label(fmt.Sprintf("Track sizes   ·   padding %.0f   ·   gap %.0f", theme.Padding, theme.Gap), goi.LabelStyle{Text: u.Theme.Muted, Height: 24})
		if d.live == nil {
			return
		}
		for _, t := range d.live.tracks {
			if !t.visible {
				continue
			}
			axis := "widths"
			if t.vertical {
				axis = "heights"
			}
			var line strings.Builder
			fmt.Fprintf(&line, "%s  %s    ", t.name, axis)
			for i, size := range t.sizes {
				if i != 0 {
					line.WriteString("   /   ")
				}
				line.WriteString(strconv.FormatFloat(float64(size), 'f', 1, 32))
			}
			info.Label(line.String(), goi.LabelStyle{Wrap: true, Height: 24})
		}
	})
}
