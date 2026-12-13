package main

import (
	"fmt"
	"math"

	"github.com/loissascha/goi"
)

func (g *gallery) preview(ui *goi.UI) {
	heading(ui, "03   /   Canvas")
	ui.Label(g.title)
	color := accents[g.palette]

	// Canvas is for display-only content. The slider scales the waveform.
	ui.Canvas(100, func(r *goi.Renderer, b goi.Rect) error {
		const samples = 32
		step := b.W / samples
		for i := range samples {
			wave := float32(math.Sin(float64(i) * 0.45))
			height := wave * (b.H - 10) * g.level / 100
			bar := goi.Rect{X: b.X + float32(i)*step, Y: b.Y + (b.H-height-5)/2, W: step * 0.65, H: 5}
			if !g.dots {
				bar.H = max(5, float32(math.Abs(float64(height))))
				bar.Y = b.Y + (b.H-bar.H)/2
			}
			if err := fill(r, bar, color); err != nil {
				return err
			}
		}
		return nil
	})
	ui.Separator()

	heading(ui, "Interactive canvas")
	ui.InteractiveCanvas("position", 120, func(r *goi.Renderer, b goi.Rect, p goi.Pointer) error {
		// Pointer coordinates are local to the canvas. Store fractions so
		// the marker stays in the same relative position after a resize.
		if p.Held || p.Clicked {
			g.x = min(1, max(0, p.X/b.W))
			g.y = min(1, max(0, p.Y/b.H))
		}
		if g.grid {
			line := ui.Theme.Muted
			line.A = 64
			if err := drawGrid(r, b, line); err != nil {
				return err
			}
		}
		x, y := b.X+g.x*b.W, b.Y+g.y*b.H
		return fill(r, goi.Rect{X: x - 6, Y: y - 6, W: 12, H: 12}, color)
	})
	ui.Label(fmt.Sprintf("X: %.0f%%     Y: %.0f%%", 100*g.x, 100*g.y))
}

// Renderer coordinates are window-relative, so add the canvas origin.
func drawGrid(r *goi.Renderer, b goi.Rect, color goi.Color) error {
	for i := 1; i < 8; i++ {
		x := b.X + b.W*float32(i)/8
		if err := fill(r, goi.Rect{X: x, Y: b.Y, W: 1, H: b.H}, color); err != nil {
			return err
		}
	}
	for i := 1; i < 4; i++ {
		y := b.Y + b.H*float32(i)/4
		if err := fill(r, goi.Rect{X: b.X, Y: y, W: b.W, H: 1}, color); err != nil {
			return err
		}
	}
	return nil
}

func fill(r *goi.Renderer, b goi.Rect, c goi.Color) error {
	if err := r.SetDrawColor(c.R, c.G, c.B, c.A); err != nil {
		return err
	}
	return r.RenderFillRect(&b)
}
