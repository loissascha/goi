//go:build !sdl3 && ((linux && goiwayland) || (darwin && goicocoa))

package goi

import (
	"image"
	"math"
)

// Content is laid out at its own origin, including application canvas draws.
// Translate its finished batches once, then paint chrome in a separate clip.
func (b *titleBar) paint(r *Renderer, s *windowState, top int) error {
	if top == 0 {
		return nil
	}
	content := r.bounds
	for i := range r.vertices {
		r.vertices[i].Position.Y += float32(top)
	}
	for i := range r.batches {
		r.batches[i].clip = r.batches[i].clip.Add(image.Pt(0, top))
	}
	r.bounds = image.Rect(0, 0, content.Dx(), top)
	r.clip = r.bounds
	defer func() {
		r.bounds = image.Rect(0, 0, content.Dx(), content.Dy()+top)
		r.clip = r.bounds
	}()
	u := &UI{Width: b.bounds.W, Height: b.bounds.H, frameState: &frameState{r: r, font: s.cache, scale: r.scale}}
	ctx := TitleBarContext{Renderer: r, Bounds: b.bounds, Content: b.content, State: s.window,
		DrawText: func(rect Rect, text string, color Color) error {
			if rect.W <= 0 || rect.H <= 0 {
				return nil
			}
			return s.cache.draw(r, rect, rect, text, color, r.scale, 0)
		}}
	style := b.style
	bg, fg := style.Background, style.Foreground
	if !s.window.Focused {
		bg, fg = style.InactiveBackground, style.InactiveForeground
	}
	if style.DrawBar != nil {
		u.check(style.DrawBar(ctx))
	} else {
		u.fill(b.bounds, bg)
		u.fill(Rect{Y: b.bounds.H - 1, W: b.bounds.W, H: 1}, style.Divider)
		title := inset(b.content, 6)
		if style.CenterTitle {
			textWidth := u.font.width(s.window.Title, u.scale)
			space := max(0, min(title.W-textWidth, (b.bounds.W-textWidth)/2-title.X))
			title.X += space
			title.W -= space
		} else if s.window.Focused && title.W > 16 {
			u.rounded(Rect{X: title.X, Y: title.H/2 - 7, W: 3, H: 14}, 1.5, style.Accent)
			title.X += 11
			title.W -= 11
		}
		u.label(title, s.window.Title, fg, 0)
	}
	hover := b.hit()
	for _, button := range b.buttons[:b.count] {
		button.Hovered = hover == button.Button
		button.Pressed = b.pressed == button.Button
		r.clip = r.bounds
		if style.DrawButton != nil {
			u.check(style.DrawButton(ctx, button))
			continue
		}
		ink := fg
		if button.Hovered {
			fill := style.Hover
			if button.Pressed {
				fill = style.Pressed
			} else if button.Button == CloseButton {
				fill = style.CloseHover
				ink = Color{R: 255, G: 255, B: 255, A: 255}
			}
			u.rounded(button.Bounds, style.ButtonRadius, fill)
		}
		drawWindowSymbol(u, button, ink, s.window.Maximized)
	}
	return u.err
}

// Vector symbols stay crisp without depending on the application's font.
func drawWindowSymbol(u *UI, button ButtonContext, ink Color, maximized bool) {
	b := button.Bounds
	x, y := b.X+b.W/2, b.Y+b.H/2
	d := min(float32(5), b.W/4, b.H/4)
	if d < 2 {
		return
	}
	line := func(x1, y1, x2, y2 float32) {
		dx, dy := x2-x1, y2-y1
		k := float32(0.75 / math.Hypot(float64(dx), float64(dy)))
		dx, dy = -dy*k, dx*k
		col := FloatColor{float32(ink.R) / 255, float32(ink.G) / 255, float32(ink.B) / 255, float32(ink.A) / 255}
		v := []Vertex{
			{Position: Point{x + x1 + dx, y + y1 + dy}, Color: col}, {Position: Point{x + x1 - dx, y + y1 - dy}, Color: col},
			{Position: Point{x + x2 - dx, y + y2 - dy}, Color: col}, {Position: Point{x + x2 + dx, y + y2 + dy}, Color: col},
		}
		u.check(u.r.RenderGeometry(nil, v, []int32{0, 1, 2, 0, 2, 3}))
	}
	switch button.Button {
	case CloseButton:
		line(-d, -d, d, d)
		line(-d, d, d, -d)
	case MinimizeButton:
		line(-d, 2, d, 2)
	case MaximizeButton:
		right, top := d, -d
		if maximized {
			right, top = d/2, -d/2
			line(-d/2, -d, d, -d)
			line(d, -d, d, d/2)
		}
		line(-d, top, right, top)
		line(right, top, right, d)
		line(right, d, -d, d)
		line(-d, d, -d, top)
	}
}
