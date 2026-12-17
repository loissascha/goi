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

	heading(ui, "Custom widget")
	state := ui.Widget("position", 120, func(ctx goi.WidgetContext) error {
		b := ctx.Bounds
		if err := ctx.UI.DrawRect(b, ctx.Theme.Surface, ctx.Theme.Radius); err != nil {
			return err
		}
		if g.grid {
			line := ctx.Theme.Muted
			line.A = 64
			if err := drawGrid(ctx.UI, b, line); err != nil {
				return err
			}
		}
		if ctx.Focused {
			if err := ctx.UI.DrawBorder(b, ctx.Theme.Accent, 2, ctx.Theme.Radius); err != nil {
				return err
			}
		}
		x, y := b.X+g.x*b.W, b.Y+g.y*b.H
		return ctx.UI.DrawCircle(goi.Point{X: x, Y: y}, 6, color)
	})
	// Input is synchronous, even when the draw callback is deferred.
	if state.DoubleClicked {
		g.x, g.y = 0.5, 0.5
	} else if (state.Pressed || state.Clicked) && state.Bounds.W > 0 {
		g.x = min(1, max(0, state.Pointer.X/state.Bounds.W))
		g.y = min(1, max(0, state.Pointer.Y/state.Bounds.H))
	}
	ui.Canvas(36, func(_ *goi.Renderer, b goi.Rect) error {
		label := fmt.Sprintf("X: %.0f%%     Y: %.0f%%", 100*g.x, 100*g.y)
		style := ui.CaptionStyle()
		size := ui.MeasureText(label, style)
		b.X += max(0, (b.W-size.W)/2)
		b.W = min(b.W, size.W)
		return ui.DrawText(label, b, style)
	})
	ui.Tooltip("position", "Drag to position · Double-click to center")
}

// Renderer coordinates are window-relative, so add the canvas origin.
func drawGrid(ui *goi.UI, b goi.Rect, color goi.Color) error {
	for i := 1; i < 8; i++ {
		x := b.X + b.W*float32(i)/8
		if err := ui.DrawLine(goi.Point{X: x, Y: b.Y}, goi.Point{X: x, Y: b.Y + b.H}, color, 1); err != nil {
			return err
		}
	}
	for i := 1; i < 4; i++ {
		y := b.Y + b.H*float32(i)/4
		if err := ui.DrawLine(goi.Point{X: b.X, Y: y}, goi.Point{X: b.X + b.W, Y: y}, color, 1); err != nil {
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
