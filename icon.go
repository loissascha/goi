package goi

import (
	"bytes"
	"fmt"
	"image"
	"math"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

// Icon is a reusable monochrome SVG. Create it once outside the frame callback.
type Icon struct {
	svg *oksvg.SvgIcon
}

// NewSVGIcon parses a simple SVG with a positive viewBox or dimensions.
// Fills and strokes (including currentColor) contribute opacity, not color.
func NewSVGIcon(data []byte) (*Icon, error) {
	s, err := oksvg.ReadReplacingCurrentColor(bytes.NewReader(data), "#ffffff")
	if err != nil {
		return nil, fmt.Errorf("goi: parse SVG icon: %w", err)
	}
	if !(s.ViewBox.W > 0 && s.ViewBox.H > 0) || len(s.SVGPaths) == 0 {
		return nil, fmt.Errorf("goi: SVG icon needs positive dimensions and drawable shapes")
	}
	return &Icon{svg: s}, nil
}

type iconKey struct {
	icon *Icon
	size int
}

func (i *Icon) mask(size int) []byte {
	s := *i.svg // SetTarget changes the transform; keep the original reusable.
	n := float64(size)
	scale := n / max(s.ViewBox.W, s.ViewBox.H)
	w, h := s.ViewBox.W*scale, s.ViewBox.H*scale
	s.SetTarget((n-w)/2, (n-h)/2, w, h)
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	scanner := rasterx.NewScannerGV(size, size, img, img.Bounds())
	s.Draw(rasterx.NewDasher(size, size, scanner), 1)
	for j := 0; j < len(img.Pix); j += 4 {
		img.Pix[j], img.Pix[j+1], img.Pix[j+2] = 255, 255, 255
	}
	return img.Pix
}

// DrawIcon fits an icon into window-relative bounds using the current canvas
// clip. It does not advance layout. Use inside Canvas or InteractiveCanvas.
func (u *UI) DrawIcon(icon *Icon, b Rect, tint Color) error {
	if !u.canDraw() || icon == nil || icon.svg == nil || b.W <= 0 || b.H <= 0 {
		return nil
	}
	side := min(b.W, b.H)
	dst := Rect{X: b.X + (b.W-side)/2, Y: b.Y + (b.H-side)/2, W: side, H: side}
	// Bound large masks and bucket larger sizes to conserve shared atlas space.
	size := max(1, int(math.Round(float64(min(side*u.scale, 128)))))
	if size > 32 {
		size = (size + 7) &^ 7
	}
	key := iconKey{icon, size}
	t := u.font.icons[key]
	if t == nil {
		var err error
		t, err = newGlyphTexture(u.r, size, size, icon.mask(size))
		if err != nil {
			return err
		}
		if u.font.icons == nil {
			u.font.icons = make(map[iconKey]*Texture)
		}
		u.font.icons[key] = t
	}
	return drawMask(u.r, t, dst, tint)
}

// IconStyle changes a standalone icon's tint and horizontal placement.
type IconStyle struct {
	Tint  Color
	Align TextAlign
}

// LabelStyle applies to both Label and IconLabel. Height is per line.
type LabelStyle struct {
	Text              Color
	FontSize, Height  float32
	Align             TextAlign
	Wrap, Ellipsis    bool
	MaxLines          int
	IconSize, IconGap float32
	IconTint          Color
	TrailingIcon      bool
}

// ButtonStyle applies to both Button and IconButton.
type ButtonStyle struct {
	Background, HoverBackground, PressedBackground, DisabledBackground Paint
	Text, HoverText, PressedText, DisabledText                         Color
	BorderColor                                                        Color
	BorderWidth, Radius, Height, Padding, FontSize                     float32
	Align                                                              TextAlign
	IconSize, IconGap                                                  float32
	IconTint                                                           Color
	TrailingIcon, Ellipsis                                             bool
}

// Icon draws an icon in logical units, aligned to the starting edge by default.
func (u *UI) Icon(icon *Icon, size float32, style ...IconStyle) {
	s := styled(u.styles().Icon, style)
	u.prefer(size)
	b := u.nextRow(max(0, size))
	if s.Align == AlignCenter {
		b.X += max(0, (b.W-size)/2)
	}
	if u.alignment(s.Align) == AlignRight {
		b.X += max(0, b.W-size)
	}
	b.W = min(b.W, size)
	u.tintIcon(icon, b, colorOr(s.Tint, u.Theme.Text))
}

func (u *UI) tintIcon(icon *Icon, b Rect, tint Color) {
	u.canvas(b, func(_ *Renderer, b Rect) error {
		return u.DrawIcon(icon, b, tint)
	})
}

func (u *UI) iconLabel(b Rect, icon *Icon, text string, s LabelStyle) {
	s.Align = u.alignment(s.Align)
	if b.W <= 0 || b.H <= 0 {
		return
	}
	c := colorOr(s.Text, u.Theme.Text)
	if icon != nil && icon.svg != nil {
		size := min(positive(s.IconSize, u.Theme.FontSize), b.H, b.W)
		gap := dimension(s.IconGap, u.Theme.Gap)
		width := float32(0)
		if text == "" {
			gap = 0
		} else {
			width = min(max(0, b.W-size-gap), u.typeface().width(text, u.scale))
		}
		free := max(0, b.W-size-gap-width)
		if s.Align == AlignCenter {
			b.X += free / 2
		}
		if s.Align == AlignRight {
			b.X += free
		}
		box := Rect{X: b.X, Y: b.Y, W: size, H: b.H}
		if s.TrailingIcon != (u.Direction == RightToLeft) {
			box.X += width + gap
		} else {
			b.X += size + gap
		}
		u.tintIcon(icon, box, colorOr(s.IconTint, c))
		b.W = width
		s.Align = AlignLeft
	}
	if s.Ellipsis && text != "" && u.typeface().width(text, u.scale) > b.W {
		text = u.ellipsize(text, b.W)
	}
	u.alignedLabel(b, text, c, s.Align)
}

func (u *UI) ellipsize(text string, width float32) string {
	f := u.typeface()
	n := f.advanceTo(text, max(0, width-f.width("…", u.scale)), u.scale, 1)
	return text[:n] + "…"
}

// IconLabel draws an icon before the label at Theme.FontSize.
func (u *UI) IconLabel(icon *Icon, text string, style ...LabelStyle) {
	s := styled(u.styles().Label, style)
	h := positive(s.Height, max(u.Theme.Height, s.FontSize+4))
	if !u.valid() {
		return
	}
	if u.preferred != nil {
		body := u.withFontSize(s.FontSize)
		u.prefer(body.iconTextWidth(icon, text, h, s.IconSize, s.IconGap))
	}
	if !s.Wrap {
		b := u.nextRow(h)
		u.semanticLabel(b, "label", text)
		u.withFontSize(s.FontSize).iconLabel(b, icon, text, s)
		return
	}
	body := *u
	body.Theme.FontSize = positive(s.FontSize, u.Theme.FontSize)
	indent := float32(0)
	if icon != nil {
		indent = min(h, positive(s.IconSize, body.Theme.FontSize)) + dimension(s.IconGap, u.Theme.Gap)
	}
	lines := body.wrap(text, max(0, u.w-indent))
	count := len(lines)
	if s.MaxLines > 0 {
		count = min(count, s.MaxLines)
	}
	b := u.nextRow(float32(count) * h)
	u.semanticLabel(b, "label", text)
	b.H = h
	for i, line := range lines[:count] {
		row := b
		if i > 0 {
			icon = nil
			row.W -= indent
			if s.TrailingIcon == (u.Direction == RightToLeft) {
				row.X += indent
			}
		}
		str := text[line.start:line.end]
		if i == count-1 && count < len(lines) && s.Ellipsis {
			str = body.ellipsize(str, b.W-indent)
		}
		body.iconLabel(row, icon, str, s)
		b.Y += h
	}
}

// IconButton behaves like Button. An empty label centers the icon.
func (u *UI) IconButton(id string, icon *Icon, label string, style ...ButtonStyle) bool {
	return u.buttonContent(id, icon, label, false, style...)
}

// Label drawing can be deferred by a panel. Only copy the UI when the
// text actually needs a different theme from its enclosing region.
func (u *UI) withFontSize(size float32) *UI {
	if size <= 0 || size == u.Theme.FontSize {
		return u
	}
	body := *u
	body.Theme.FontSize = size
	return &body
}

func (u *UI) buttonContent(id string, icon *Icon, label string, arrow bool, style ...ButtonStyle) bool {
	id = u.widgetID(id)
	s := styled(u.styles().Button, style)
	b := u.nextRow(positive(s.Height, u.Theme.Height))
	body := u.withFontSize(s.FontSize)
	if u.preferred != nil {
		width := body.iconTextWidth(icon, label, b.H, s.IconSize, s.IconGap)
		if label != "" || icon == nil {
			width += 2 * dimension(s.Padding, 12)
		}
		if arrow {
			width += min(b.H/3, body.Theme.FontSize*.75) + 6
		}
		u.prefer(width)
	}
	if u.semantics != nil {
		u.semanticControl(id, "button", label, b)
	}
	if u.disabled {
		s.Background = paintOr(s.DisabledBackground, s.Background)
		s.Text = colorOr(s.DisabledText, u.Theme.Muted)
	}
	events, hover, pressed := u.surface(id, b, false, SurfaceStyle{
		Background: s.Background, HoverBackground: s.HoverBackground, PressedBackground: s.PressedBackground,
		BorderColor: s.BorderColor, BorderWidth: s.BorderWidth, Radius: s.Radius,
	})
	if hover {
		s.Text = colorOr(s.HoverText, s.Text)
	}
	if pressed {
		s.Text = colorOr(s.PressedText, s.Text)
	}
	if label == "" && icon != nil {
		if s.Align == AlignDefault {
			s.Align = AlignCenter
		}
	} else {
		b = inset(b, dimension(s.Padding, 12))
	}
	if arrow && b.W > 0 {
		size := min(b.W, b.H/3, body.Theme.FontSize*.75)
		x, y := b.X+b.W-size, b.Y+b.H/2-size/4
		if u.Direction == RightToLeft {
			x = b.X
		}
		color := floatColor(colorOr(s.Text, u.Theme.Text))
		u.canvas(b, func(r *Renderer, _ Rect) error {
			return r.RenderGeometry(nil, []Vertex{
				{Position: Point{X: x, Y: y}, Color: color},
				{Position: Point{X: x + size, Y: y}, Color: color},
				{Position: Point{X: x + size/2, Y: y + size/2}, Color: color},
			}, []int32{0, 1, 2})
		})
		b.W = max(0, b.W-size-6)
		if u.Direction == RightToLeft {
			b.X += size + 6
		}
	}
	body.iconLabel(b, icon, label, LabelStyle{Text: s.Text, Align: s.Align, IconSize: s.IconSize, IconGap: s.IconGap, IconTint: s.IconTint, TrailingIcon: s.TrailingIcon, Ellipsis: s.Ellipsis})
	return activated(events)
}
