// Command window demonstrates window state and custom Goi decorations.
package main

import (
	"flag"
	"fmt"
	"log"
	"math"

	"github.com/loissascha/goi"
)

func main() {
	renderer := flag.String("renderer", "", "renderer supported by the selected backend")
	auto := flag.Bool("auto", false, "prefer the desktop's decorations")
	standard := flag.Bool("standard", false, "use the built-in title bar style")
	flag.Parse()
	theme := goi.Dark()
	theme.Background = goi.Color{R: 21, G: 24, B: 38, A: 255}
	theme.Accent = goi.Color{R: 140, G: 224, B: 205, A: 255}
	opts := goi.Options{Title: "Soundings", Width: 540, Height: 340, MinWidth: 340, MinHeight: 260, Theme: &theme, Renderer: *renderer}
	if !*auto {
		opts.Decorations = goi.DecorationsClient
	}
	if !*standard {
		bar := goi.DefaultTitleBar(theme)
		bar.Height, bar.Padding = 52, 14
		bar.ButtonWidth, bar.ButtonHeight, bar.ButtonGap = 24, 30, 2
		bar.Left = []goi.WindowButton{goi.CloseButton, goi.MinimizeButton, goi.MaximizeButton}
		bar.Right = nil
		bar.DrawBar, bar.DrawButton = paintBar, paintButton
		opts.TitleBar = &bar
	}
	title := opts.Title
	err := goi.Run(opts, func(ui *goi.UI) {
		w := ui.Window()
		state := w.State()
		ui.Label(fmt.Sprintf("%s   /   %.0f × %.0f   /   Goi title bar: %t", state.Backend, ui.Width, ui.Height, state.ClientDecorated))
		ui.Separator()
		ui.Label("Window title")
		ui.TextField("title", "Type a title", &title)
		w.SetTitle(title)
		ui.Row(func() {
			if ui.Button("min", "Minimize") {
				w.Minimize()
			}
		}, func() {
			if state.Maximized || state.Fullscreen {
				if ui.Button("restore", "Restore") {
					w.Restore()
				}
			} else if ui.Button("max", "Maximize") {
				w.Maximize()
			}
		})
		label := "Enter fullscreen"
		if state.Fullscreen {
			label = "Exit fullscreen"
		}
		if ui.Button("full", label) {
			w.SetFullscreen(!state.Fullscreen)
		}
		if ui.Button("quit", "Close window") {
			ui.Close()
		}
	})
	if err != nil {
		log.Fatal(err)
	}
}

func paintBar(c goi.TitleBarContext) error {
	r, b := c.Renderer, c.Bounds
	left, right := goi.FloatColor{R: .18, G: .19, B: .32, A: 1}, goi.FloatColor{R: .1, G: .28, B: .31, A: 1}
	if !c.State.Focused {
		right = left
	}
	v := []goi.Vertex{
		{Position: goi.Point{}, Color: left}, {Position: goi.Point{X: b.W}, Color: right},
		{Position: goi.Point{X: b.W, Y: b.H}, Color: right}, {Position: goi.Point{Y: b.H}, Color: left},
	}
	if err := r.RenderGeometry(nil, v, []int32{0, 1, 2, 0, 2, 3}); err != nil {
		return err
	}
	box := c.Content
	if box.W < 65 {
		return nil
	}
	// A small waveform and an application-controlled title.
	if err := r.SetDrawColor(140, 224, 205, 255); err != nil {
		return err
	}
	for i, h := range []float32{6, 14, 22, 10, 16, 6} {
		if err := r.RenderFillRect(&goi.Rect{X: box.X + 16 + float32(i)*4, Y: (box.H - h) / 2, W: 2, H: h}); err != nil {
			return err
		}
	}
	box.X += 52
	box.W -= 52
	return c.DrawText(box, c.State.Title, goi.Color{R: 238, G: 245, B: 255, A: 255})
}

func paintButton(c goi.TitleBarContext, button goi.ButtonContext) error {
	col := goi.FloatColor{R: .45, G: .88, B: .75, A: 1}
	switch button.Button {
	case goi.CloseButton:
		col = goi.FloatColor{R: 1, G: .46, B: .48, A: 1}
	case goi.MinimizeButton:
		col = goi.FloatColor{R: 1, G: .77, B: .38, A: 1}
	}
	if !c.State.Focused && !button.Hovered {
		col = goi.FloatColor{R: .55, G: .58, B: .69, A: 1}
	}
	radius := float32(6)
	if button.Hovered {
		radius = 8
	}
	if button.Pressed {
		radius = 5
	}
	b := button.Bounds
	var v [24]goi.Vertex
	for i := range v {
		angle := 2 * math.Pi * float64(i) / float64(len(v))
		v[i] = goi.Vertex{Position: goi.Point{X: b.X + b.W/2 + radius*float32(math.Cos(angle)), Y: b.Y + b.H/2 + radius*float32(math.Sin(angle))}, Color: col}
	}
	var indices [66]int32
	for i := range 22 {
		indices[3*i+1], indices[3*i+2] = int32(i+1), int32(i+2)
	}
	return c.Renderer.RenderGeometry(nil, v[:], indices[:])
}
