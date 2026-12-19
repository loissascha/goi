// Command studio is an in-memory landscape and caption editor.
package main

import (
	"flag"
	"fmt"
	"image"
	"log"
	"math"
	"strings"

	"github.com/loissascha/goi"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
)

type studio struct {
	pixels         *image.NRGBA
	src            *goi.DynamicImage
	view           goi.ImageView
	sky            goi.Gradient
	skySpans       []image.Rectangle
	stop, face     int
	faces          []*goi.Typeface
	guides, smooth bool
	split          float32
	editor         goi.TextEditor
	caption, query string
}

func face(name string, data []byte) *goi.Typeface {
	f, err := goi.NewTypeface(name, data)
	if err != nil {
		log.Fatal(err)
	}
	return f
}

// The terrain and sun never change. Record the visible runs of sky once.
func (a *studio) landscape() {
	var ridges [480][3]int
	for x := range ridges {
		for j := range ridges[x] {
			t := float64(x)/67 + float64(j)*2
			ridges[x][j] = 184 + 42*j + int(30*math.Sin(t)+11*math.Cos(3*t))
		}
	}
	for y := range 320 {
		start := 0
		for x := range 480 {
			var c goi.Color
			if (x-320)*(x-320)+(y-124)*(y-124) < 43*43 {
				c = goi.Color{R: 255, G: 232, B: 178, A: 255}
			}
			for j, ink := range []goi.Color{{R: 106, G: 83, B: 121, A: 255}, {R: 60, G: 60, B: 92, A: 255}, {R: 27, G: 38, B: 57, A: 255}} {
				if y > ridges[x][j] {
					c = ink
				}
			}
			if c.A != 0 {
				if start < x {
					a.skySpans = append(a.skySpans, image.Rect(start, y, x, y+1))
				}
				start = x + 1
				a.pixels.SetNRGBA(x, y, c)
			}
		}
		if start < 480 {
			a.skySpans = append(a.skySpans, image.Rect(start, y, 480, y+1))
		}
	}
	a.paint()
}

func (a *studio) paint() {
	var dirty image.Rectangle
	for _, span := range a.skySpans {
		c := a.sky.Sample(float32(span.Min.Y) / 319)
		if a.pixels.NRGBAAt(span.Min.X, span.Min.Y) == c {
			continue
		}
		for x := span.Min.X; x < span.Max.X; x++ {
			a.pixels.SetNRGBA(x, span.Min.Y, c)
		}
		dirty = dirty.Union(span)
	}
	if !dirty.Empty() {
		a.src.MarkDirtyRect(dirty)
	}
}

func (a *studio) overlay(u *goi.UI, r goi.ImageViewResult) error {
	if a.guides {
		b := r.Image
		c := goi.Color{R: 255, G: 255, B: 255, A: 140}
		for _, t := range []float32{1.0 / 3, 2.0 / 3} {
			x, y := b.X+b.W*t, b.Y+b.H*t
			if err := u.DrawLine(goi.Point{X: x, Y: b.Y}, goi.Point{X: x, Y: b.Y + b.H}, c, 1); err != nil {
				return err
			}
			if err := u.DrawLine(goi.Point{X: b.X, Y: y}, goi.Point{X: b.X + b.W, Y: y}, c, 1); err != nil {
				return err
			}
		}
	}
	if r.Inside && r.Zoom >= 5 {
		return u.DrawBorder(goi.Rect{X: r.Image.X + float32(r.Pixel.X)*r.Zoom, Y: r.Image.Y + float32(r.Pixel.Y)*r.Zoom, W: r.Zoom, H: r.Zoom}, u.Theme.Text, 1)
	}
	return nil
}

func (a *studio) controls(u *goi.UI) {
	u.Label("Sky gradient", u.HeadingStyle())
	if u.GradientEditor("sky", &a.sky, &a.stop) {
		a.paint()
	}
	u.Label("Drag stops or double-click to add.", goi.LabelStyle{Text: u.Theme.Muted})
	u.Separator()
	u.Label("Caption", u.HeadingStyle())
	u.FontPicker("font", a.faces, &a.face)
	search := u.Split(goi.Flex(1), goi.Fixed(68), goi.Fixed(68))
	submit := search[0].TextField("find", "Find text", &a.query)
	prev := search[1].Button("prev", "Prev")
	next := search[2].Button("next", "Next")
	if prev || next || submit {
		if a.editor.Find(a.caption, a.query, prev) {
			u.Focus("caption")
		} else {
			u.Toast("No match", 0)
		}
	}
	var spans []goi.TextSpan
	for at := 0; a.query != ""; {
		j := strings.Index(a.caption[at:], a.query)
		if j < 0 {
			break
		}
		at += j
		spans = append(spans, goi.TextSpan{Start: at, End: at + len(a.query), Text: u.Theme.Accent, Underline: u.Theme.Accent})
		at += len(a.query)
	}
	u.TextArea("caption", "Write a caption", &a.caption, 148, goi.TextAreaOptions{Editor: &a.editor, Indent: 2, LineNumbers: true, Spans: spans})
	u.Label("Tab indents. Shift+Tab outdents.", goi.LabelStyle{Text: u.Theme.Muted})
}

func (a *studio) frame(u *goi.UI) {
	switch u.Toolbar([]goi.Tool{
		{ID: "fit", Label: "Fit"},
		{ID: "actual", Label: "1:1"},
		{ID: "guides", Label: "Guides", Active: a.guides},
		{ID: "smooth", Label: "Smooth", Active: a.smooth},
	}) {
	case "fit":
		a.view = goi.ImageView{}
	case "actual":
		a.view = goi.ImageView{Zoom: 1 / u.Scale()}
	case "guides":
		a.guides = !a.guides
	case "smooth":
		a.smooth = !a.smooth
	}
	rows := u.SplitVertical(goi.Flex(1), goi.Fixed(u.Theme.Height))
	h := rows[0].AvailableHeight()
	p := rows[0].Splitter("layout", &a.split, h, goi.SplitterOptions{MinLeft: 260, MinRight: 310, ResetFraction: .63})
	p[1].ScrollArea("controls", h, nil, a.controls)
	left := p[0].SplitVertical(goi.Flex(1), goi.Fixed(76))
	r := left[0].ImageViewer("landscape", a.src, left[0].AvailableHeight(), &a.view, goi.ImageViewerOptions{Overlay: a.overlay, Smooth: a.smooth})
	t := u.Theme
	t.Typeface = a.faces[a.face]
	left[1].WithTheme(t, func(v *goi.UI) {
		v.Label(a.caption, goi.LabelStyle{Wrap: true, FontSize: 20, Height: 25, MaxLines: 3, Ellipsis: true, Align: goi.AlignCenter})
	})
	status := "Drag to pan. Wheel to zoom. Hover to inspect pixels."
	if r.Inside {
		status = fmt.Sprintf("Pixel %d, %d     %s", r.Pixel.X, r.Pixel.Y, goi.Hex(r.Color))
	}
	rows[1].StatusBar(goi.StatusItem{Text: status}, goi.StatusItem{Text: fmt.Sprintf("%.0f%%", r.Zoom*u.Scale()*100), Width: goi.Fixed(96), Align: goi.AlignRight})
}

func main() {
	renderer := flag.String("renderer", "", "renderer (e.g. software, gles or metal)")
	smooth := flag.Bool("smooth", false, "start with bilinear image filtering")
	flag.Parse()
	a := studio{pixels: image.NewNRGBA(image.Rect(0, 0, 480, 320)), split: .63,
		faces: []*goi.Typeface{nil, face("Go Bold", gobold.TTF), face("Go Italic", goitalic.TTF), face("Go Mono", gomono.TTF)}, face: 2,
		sky: goi.Gradient{{Position: 0, Color: goi.Color{R: 50, G: 57, B: 109, A: 255}}, {Position: .45, Color: goi.Color{R: 231, G: 127, B: 130, A: 255}}, {Position: 1, Color: goi.Color{R: 255, G: 219, B: 146, A: 255}}}, stop: 1,
		caption: "Evening on the ridge\nThe last light settles over the hills.", query: "the",
	}
	a.src = goi.NewDynamicImage(a.pixels)
	a.smooth = *smooth
	a.landscape()
	if err := goi.Run(goi.Options{Title: "Goi studio", OnDemand: true, Renderer: *renderer, Width: 1030, Height: 700, MinWidth: 640, MinHeight: 400}, a.frame); err != nil {
		log.Fatal(err)
	}
}
