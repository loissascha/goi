package goi

import (
	"math"
	"time"
)

// Spinner draws an animated activity indicator with an optional label.
// Declare it each frame while work is pending.
func (u *UI) Spinner(label string) {
	b := u.next(u.Theme.Height)
	size := min(b.W, b.H, 32)
	if size <= 0 {
		return
	}
	phase := int(time.Now().UnixMilli() / 80 % 12)
	d := size / 7
	for j := range 12 {
		y, x := math.Sincos(float64(j) * math.Pi / 6)
		c := u.Theme.Accent
		c.A = uint8(int(c.A) * (13 - (phase-j+12)%12) / 13)
		u.rounded(Rect{
			X: b.X + size/2 + float32(x)*size*0.36 - d/2,
			Y: b.Y + b.H/2 + float32(y)*size*0.36 - d/2,
			W: d, H: d,
		}, d/2, c)
	}
	b.X += size + u.Theme.Gap
	b.W -= size + u.Theme.Gap
	u.label(b, label, u.Theme.Text, 0)
}

// Toast shows a temporary message over the bottom of the window. Call
// once per event. A new message replaces the previous one; an empty
// message dismisses it. Nonpositive durations default to three seconds.
func (u *UI) Toast(message string, duration time.Duration) {
	if !u.valid() {
		return
	}
	if duration <= 0 {
		duration = 3 * time.Second
	}
	u.window.toast = message
	u.window.toastUntil = time.Now().Add(duration)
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
	w := min(u.Width, u.font.width(s.toast, u.scale)+32)
	h := u.Theme.Height
	b := Rect{X: (u.Width - w) / 2, Y: max(0, u.Height-h-u.Theme.Padding), W: w, H: h}
	u.rounded(b, u.Theme.Radius, u.Theme.Text)
	u.label(inset(b, 16), s.toast, u.Theme.Background, 0)
}
