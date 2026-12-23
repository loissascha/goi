package goi

import "math"

// Choose the higher contrast foreground using relative sRGB luminance.
func contrast(c Color) Color {
	channel := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	l := 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
	if l > 0.179 {
		return Color{A: 255}
	}
	return Color{R: 255, G: 255, B: 255, A: 255}
}

func (u *UI) filledButton(bg, fg Color) ButtonStyle {
	if fg == (Color{}) {
		fg = contrast(bg)
	}
	mix := func(a, b uint8) uint8 { return uint8((int(a)*9 + int(b)) / 10) }
	hover := Color{R: mix(bg.R, fg.R), G: mix(bg.G, fg.G), B: mix(bg.B, fg.B), A: bg.A}
	return ButtonStyle{Background: Solid(bg), Text: fg, Align: AlignCenter, HoverBackground: Solid(hover),
		PressedBackground: Solid(bg), DisabledBackground: Solid(u.Theme.Surface), DisabledText: u.Theme.disabledColor()}
}

// PrimaryButton returns a customizable accent-filled button style.
func (u *UI) PrimaryButton() ButtonStyle { return u.filledButton(u.Theme.Accent, u.Theme.OnAccent) }

// DangerButton emphasizes destructive actions.
func (u *UI) DangerButton() ButtonStyle {
	return u.filledButton(colorOr(u.Theme.Danger, u.Theme.Accent), Color{})
}

// GhostButton is transparent until hovered.
func (u *UI) GhostButton() ButtonStyle {
	return ButtonStyle{Background: Solid(Color{}), HoverBackground: Solid(u.Theme.Hover), PressedBackground: Solid(u.Theme.Surface), Align: AlignCenter, BorderWidth: -1}
}

// OutlineButton adds a thin outline to GhostButton.
func (u *UI) OutlineButton() ButtonStyle {
	s := u.GhostButton()
	s.BorderWidth, s.BorderColor = 1, u.Theme.borderColor()
	return s
}

// HeadingStyle scales with the region's font size.
func (u *UI) HeadingStyle() LabelStyle {
	size := u.Theme.FontSize * 1.5
	return LabelStyle{FontSize: size, Height: max(u.Theme.Height, size+8), Text: u.Theme.Text}
}

// CaptionStyle is compact secondary text.
func (u *UI) CaptionStyle() LabelStyle {
	size := u.Theme.FontSize * 0.875
	return LabelStyle{FontSize: size, Height: size + 8, Text: u.Theme.Muted}
}

// ErrorStyle is compact validation text.
func (u *UI) ErrorStyle() LabelStyle {
	s := u.CaptionStyle()
	s.Text = colorOr(u.Theme.Danger, u.Theme.Accent)
	return s
}
