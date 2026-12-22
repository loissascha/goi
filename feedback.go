package goi

import (
	"math"
	"time"
)

type SpinnerStyle struct {
	Color, Text                 Color
	Size, Thickness, Speed, Gap float32
}

// Spinner draws an animated activity indicator with an optional label.
// Declare it each frame while work is pending.
func (u *UI) Spinner(label string, style ...SpinnerStyle) {
	s := styled(u.styles().Spinner, style)
	b := u.nextRow(u.Theme.Height)
	u.semanticLabel(b, "status", label)
	gap := dimension(s.Gap, u.Theme.Gap)
	size := min(b.H, positive(s.Size, 32))
	if u.preferred != nil && label != "" {
		u.prefer(size + gap + u.textWidth(label))
	} else {
		u.prefer(size)
	}
	size = min(b.W, size)
	if size <= 0 {
		return
	}
	phase := 0
	if !u.accessibility.ReducedMotion {
		phase = int(float64(u.Now().UnixMilli())*float64(positive(s.Speed, 1))/80) % 12
		if u.window != nil && u.window.onDemand && u.visible(b).H > 0 {
			u.RequestRedrawAfter(time.Duration(float64(80*time.Millisecond) / float64(positive(s.Speed, 1))))
		}
	}
	d := min(size/4, positive(s.Thickness, size/7))
	for j := range 12 {
		y, x := math.Sincos(float64(j) * math.Pi / 6)
		c := colorOr(s.Color, u.Theme.Accent)
		c.A = uint8(int(c.A) * (13 - (phase-j+12)%12) / 13)
		u.rounded(Rect{
			X: b.X + size/2 + float32(x)*size*0.36 - d/2,
			Y: b.Y + b.H/2 + float32(y)*size*0.36 - d/2,
			W: d, H: d,
		}, d/2, c)
	}
	b.X += size + gap
	b.W -= size + gap
	u.label(b, label, colorOr(s.Text, u.Theme.Text), 0)
}

type ToastPosition uint8

const (
	ToastBottomCenter ToastPosition = iota
	ToastBottomLeft
	ToastBottomRight
	ToastTopCenter
	ToastTopLeft
	ToastTopRight
)

type ToastOptions struct {
	Background      Paint
	Text            Color
	Icon            *Icon
	Radius, Padding float32
	Position        ToastPosition
}

// Toast shows a temporary message over the bottom of the window. Call
// once per event. A new message replaces the previous one; an empty
// message dismisses it. Nonpositive durations default to three seconds.
func (u *UI) Toast(message string, duration time.Duration, options ...ToastOptions) {
	if !u.valid() {
		return
	}
	if duration <= 0 {
		duration = 3 * time.Second
	}
	u.window.toast = message
	u.window.toastOptions = option(options)
	u.window.toastTheme = u.Theme
	u.window.toastUntil = u.Now().Add(duration)
}

func (u *UI) drawToast(now time.Time) {
	s := u.window
	if s.toast == "" {
		return
	}
	if !now.Before(s.toastUntil) {
		s.toast = ""
		return
	}
	if s.onDemand {
		u.RequestRedrawAt(s.toastUntil)
	}
	local := *u
	u = &local
	u.Theme = s.toastTheme
	o := s.toastOptions
	pad := dimension(o.Padding, 16)
	w := u.typeface().width(s.toast, u.scale) + 2*pad
	if o.Icon != nil {
		w += u.Theme.FontSize + u.Theme.Gap
	}
	w = min(w, u.Width)
	h := u.Theme.Height
	b := Rect{X: (u.Width - w) / 2, Y: max(0, u.Height-h-u.Theme.Padding), W: w, H: h}
	switch o.Position {
	case ToastBottomRight, ToastTopRight:
		b.X = max(0, u.Width-w-u.Theme.Padding)
	case ToastBottomLeft, ToastTopLeft:
		b.X = min(u.Width-w, u.Theme.Padding)
	}
	if o.Position >= ToastTopCenter {
		b.Y = min(max(0, u.Height-h), u.Theme.Padding)
	}
	u.paintBox(b, paintOr(o.Background, Solid(u.Theme.Text)), dimension(o.Radius, u.Theme.Radius))
	u.iconLabel(inset(b, pad), o.Icon, s.toast, LabelStyle{Text: colorOr(o.Text, u.Theme.Background), Ellipsis: true})
}
