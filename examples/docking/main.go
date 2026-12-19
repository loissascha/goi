// Command docking makes a mountain print with detachable editing tools.
// Pass -layout workspace.json to load a layout and enable explicit disk saves.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"math/rand/v2"
	"os"

	"github.com/loissascha/goi"
)

type studio struct {
	dock   goi.Dock
	panes  []goi.DockPane
	path   string
	saved  []byte
	status string

	print, rendered landscape
	proof           *image.RGBA
}

type landscape struct {
	edition, palette   int
	relief, layers     float32
	sunX, sunY, size   float32
	trees, halo, grain bool
}

func main() {
	renderer := flag.String("renderer", "", "renderer (software, gles or metal)")
	path := flag.String("layout", "", "load layout on startup and write here on Save layout")
	flag.Parse()
	s := &studio{path: *path, print: landscape{
		edition: 1, relief: 64, layers: 6, trees: true,
		sunX: 390, sunY: 210, size: 96, halo: true, grain: true,
	}}
	s.panes = []goi.DockPane{
		{ID: "terrain", Title: "Terrain", Side: goi.DockLeft, Draw: s.terrain},
		{ID: "sky", Title: "Sky", Side: goi.DockLeft, Draw: s.sky},
		{ID: "inks", Title: "Inks", Side: goi.DockRight, Draw: s.inks},
	}
	if s.path != "" {
		data, err := os.ReadFile(s.path)
		switch {
		case err == nil:
			s.restore(data)
		case errors.Is(err, os.ErrNotExist):
			s.status = "New layout file • Choose Save layout to create it."
		default:
			s.status = err.Error()
		}
	}
	s.dock.Renderer = *renderer
	opts := goi.Options{
		Title: "High country • Goi docking", Renderer: *renderer,
		Width: 1180, Height: 800, MinWidth: 720, MinHeight: 470,
		OnCloseRequest: func() bool {
			s.dock.CloseTools()
			return true
		},
	}
	if !goi.SupportsMultiWindow {
		if err := goi.Run(opts, s.frame); err != nil {
			log.Fatal(err)
		}
		return
	}
	group := goi.NewWindowGroup()
	s.dock.Group = group
	group.Open("main", opts, s.frame)
	if err := group.Run(); err != nil {
		log.Fatal(err)
	}
}

func (s *studio) save() {
	data, err := json.MarshalIndent(s.dock.Layout, "", "  ")
	if err == nil && s.path != "" {
		err = os.WriteFile(s.path, data, 0600)
	}
	if err != nil {
		s.status = "Save failed: " + err.Error()
		return
	}
	s.saved = data
	s.status = "Layout saved for this session."
	if s.path != "" {
		s.status = "Layout saved to " + s.path
	}
}

func (s *studio) restore(data []byte) {
	// Decode into a fresh layout so a bad file can't partially change the dock.
	var layout *goi.DockLayout
	if err := json.Unmarshal(data, &layout); err != nil {
		s.status = "Invalid layout: " + err.Error()
		return
	}
	if layout == nil {
		s.status = "Invalid layout: expected an object."
		return
	}
	s.saved = data
	s.dock.Layout = *layout
	s.status = "Layout restored."
}

func (s *studio) frame(u *goi.UI) {
	header := u.Split(goi.Fixed(168), goi.Flex(1))
	header[0].Label("High country", u.HeadingStyle())
	tools := []goi.Tool{}
	for _, pane := range s.panes {
		tools = append(tools, goi.Tool{ID: pane.ID, Label: pane.Title, Tooltip: "Show " + pane.Title})
	}
	tools = append(tools, goi.Tool{ID: "save", Label: "Save layout"},
		goi.Tool{ID: "restore", Label: "Restore", Disabled: s.saved == nil},
		goi.Tool{ID: "reset", Label: "Reset"})
	switch action := header[1].Toolbar(tools); action {
	case "":
	case "save":
		s.save()
	case "restore":
		s.restore(s.saved)
	case "reset":
		s.dock.Layout = goi.DockLayout{}
		s.status = "Default layout restored."
	default:
		// A tool on an unavailable display can always be recalled here.
		for _, p := range s.dock.Layout.Panes {
			if p.ID == action && p.Floating {
				s.dock.Layout.Move(action, p.Side)
				break
			}
		}
		s.dock.Layout.Show(action)
	}
	status := s.status
	if status == "" {
		status = "Drag tabs to rearrange tools. Use the toolbar to bring them back. Layouts are saved in memory."
	}
	u.Label(status, goi.LabelStyle{Text: u.Theme.Muted, Wrap: true})
	body := u.DockSpace("workspace", &s.dock, s.panes, u.AvailableHeight())
	body.Label("Drag on the print to move the sun.", body.CaptionStyle())
	body.InteractiveCanvas("print", body.AvailableHeight(), func(_ *goi.Renderer, b goi.Rect, p goi.Pointer) error {
		return s.preview(body, b, p)
	}, goi.CanvasOptions{Cursor: goi.CursorCrosshair})
}

func slider(u *goi.UI, label string, v *float32, low, high float32) {
	u.Label(label)
	u.Slider(label, v, low, high, goi.SliderOptions{Step: 1, ShowValue: true})
}

func (s *studio) terrain(u *goi.UI) {
	p := &s.print
	u.Label(fmt.Sprintf("Range %03d", p.edition), u.HeadingStyle())
	if u.Button("next", "New range", u.PrimaryButton()) {
		p.edition++
	}
	if u.Button("previous", "Previous range") {
		p.edition = max(1, p.edition-1)
	}
	u.Separator()
	slider(u, "Peak height", &p.relief, 10, 100)
	slider(u, "Ridges", &p.layers, 2, 8)
	u.Checkbox("trees", "Pine forest", &p.trees)
}

func (s *studio) sky(u *goi.UI) {
	p := &s.print
	u.Label("Sun", u.HeadingStyle())
	slider(u, "Radius", &p.size, 35, 120)
	slider(u, "Across", &p.sunX, 140, 500)
	slider(u, "From top", &p.sunY, 140, 320)
	u.Checkbox("halo", "Halo rings", &p.halo)
	if u.Button("center", "Center sun") {
		p.sunX, p.sunY = 320, 200
	}
}

// Each set runs from upper sky through horizon and sun to distant and near ink.
var inks = []struct {
	name   string
	colors [5]uint32
}{
	{"Ember", [5]uint32{0xef7160, 0xffcd86, 0xfff0bc, 0xc36661, 0x162c42}},
	{"Glacier", [5]uint32{0x5799b3, 0xffe6c6, 0xff885c, 0x6daaa8, 0x102e41}},
	{"After dark", [5]uint32{0x22234c, 0xd989aa, 0xffdc9e, 0x80558d, 0x151531}},
	{"Woodland", [5]uint32{0x9dcaa3, 0xffe5ad, 0xff7650, 0x75a689, 0x113935}},
}

func rgb(hex uint32) goi.Color {
	return goi.Color{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 255}
}

func (s *studio) inks(u *goi.UI) {
	u.Label("Ink sets", u.HeadingStyle())
	for i, set := range inks {
		if u.Radio(set.name, set.name, s.print.palette == i) {
			s.print.palette = i
		}
		row := u.Columns(len(set.colors))
		for j, c := range set.colors {
			if row[j].ColorSwatch(fmt.Sprintf("%s-%d", set.name, j), rgb(c)) {
				s.print.palette = i
			}
		}
	}
	u.Separator()
	u.Checkbox("grain", "Paper grain", &s.print.grain)
}

func (s *studio) preview(u *goi.UI, b goi.Rect, p goi.Pointer) error {
	scale := min(b.W/688, b.H/770)
	if scale <= 0 {
		return nil
	}
	x, y := b.X+(b.W-688*scale)/2, b.Y+(b.H-770*scale)/2
	rect := func(l, t, w, h float32) goi.Rect {
		return goi.Rect{X: x + l*scale, Y: y + t*scale, W: w * scale, H: h * scale}
	}
	art := rect(24, 24, 640, 640)
	if p.Held || p.Clicked {
		s.print.sunX = min(500, max(140, (b.X+p.X-art.X)/scale))
		s.print.sunY = min(320, max(140, (b.Y+p.Y-art.Y)/scale))
	}
	if s.proof == nil || s.print != s.rendered {
		s.proof = s.print.render()
		s.rendered = s.print
	}
	if err := u.DrawRect(rect(0, 0, 688, 770), rgb(0xfff5df)); err != nil {
		return err
	}
	if err := u.DrawImageLinear(s.proof, art); err != nil {
		return err
	}
	set := inks[s.print.palette]
	style := goi.LabelStyle{Text: rgb(set.colors[4]), FontSize: 36 * scale}
	if err := u.DrawText("H I G H   C O U N T R Y", rect(24, 664, 470, 106), style); err != nil {
		return err
	}
	style.Align, style.FontSize = goi.AlignRight, 20*scale
	return u.DrawText(fmt.Sprintf("%s  /  %03d", set.name, s.print.edition), rect(490, 664, 174, 106), style)
}

func (p landscape) render() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 640, 640))
	c := inks[p.palette].colors
	sky := goi.Gradient{{Color: rgb(c[0])}, {Position: 1, Color: rgb(c[1])}}
	ridges := goi.Gradient{{Color: rgb(c[3])}, {Position: 1, Color: rgb(c[4])}}
	sun := rgb(c[2])
	for y := range 640 {
		bg := sky.Sample(float32(y) / 360)
		for x := range 640 {
			dx, dy := float32(x)-p.sunX, float32(y)-p.sunY
			d := float32(math.Sqrt(float64(dx*dx+dy*dy))) - p.size
			ink := bg
			if d <= 0 || p.halo && (d > 7 && d < 10 || d > 16 && d < 17.5) {
				ink = sun
			}
			img.SetRGBA(x, y, color.RGBA(ink))
		}
	}
	// Superimpose waves of decreasing amplitude, then stamp firs on the last ridge.
	rng := rand.New(rand.NewPCG(uint64(p.edition), 42))
	for i := range int(p.layers) {
		depth := float32(i) / (p.layers - 1)
		ink := color.RGBA(ridges.Sample(depth))
		phase := rng.Float64() * 2 * math.Pi
		for x := range 640 {
			a := float64(x)/67 + phase
			wave := math.Sin(a) + .36*math.Sin(2.7*a) + .14*math.Sin(8*a) + .05*math.Sin(23*a)
			top := int(302 + depth*245 + p.relief*(1-depth*.55)*float32(wave))
			for y := top; y < 640; y++ {
				img.SetRGBA(x, y, ink)
			}
			if p.trees && depth == 1 && x%9 == 0 {
				h := 18 + rng.IntN(70)
				for j := range h + 12 {
					width := (j + j%(h/3)) / 9
					for k := -width; k <= width; k++ {
						img.SetRGBA(x+k, top-h+j, ink)
					}
				}
			}
		}
	}
	if p.grain {
		noise := rand.New(rand.NewPCG(2, 3))
		for i := 0; i < len(img.Pix); i += 4 {
			delta := noise.IntN(23) - 11
			for j := range 3 {
				img.Pix[i+j] = uint8(min(255, max(0, int(img.Pix[i+j])+delta)))
			}
		}
	}
	return img
}
