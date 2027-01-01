//go:build !android && !sdl3 && (goiwayland || !goix11)

package layer

import (
	"image"
	"math"
	"strings"

	"github.com/loissascha/goi"
)

// The parent frame runs while the Wayland owner waits. Queue all protocol
// operations; never create a second renderer from the presenting worker.
func (s *Surface) presentTooltip(info goi.TooltipInfo) bool {
	if info.Text == "" {
		if s.tip != nil {
			s.tip.Close()
			s.tip = nil
		}
		s.tipFallback = false
		return false
	}
	if s.tipFallback {
		return false
	}
	b := info.Anchor
	anchor := image.Rect(int(b.X), int(b.Y), int(math.Ceil(float64(b.X+b.W))), int(math.Ceil(float64(b.Y+b.H))))
	w, h := int(math.Ceil(float64(info.Width))), int(math.Ceil(float64(info.Theme.Height)))
	inline := anchor.Empty() || w <= 0 || w > 1024 || h <= 0 || h > 512 || strings.ContainsAny(info.Text, "\r\n") || info.Options.MaxWidth > 0 && info.Width > info.Options.MaxWidth
	if s.tip != nil {
		old := s.tip
		if !inline && old.anchor == anchor && old.opts.Width == w && old.opts.Height == h && old.tipInfo.Text == info.Text && old.theme == info.Theme {
			*old.tipInfo = info
			old.RequestRedraw()
			return true
		}
		old.Close()
		s.tip = nil
	}
	// Preserve wrapping in the existing inline path.
	if inline {
		return false
	}
	return s.openTooltip(info, anchor, w, h)
}

func (s *Surface) openTooltip(info goi.TooltipInfo, anchor image.Rectangle, w, h int) bool {
	o := Options{Placement: s.opts.TooltipPlacement, Width: w, Height: h, InputRegion: []image.Rectangle{}, Transparent: true, Theme: &info.Theme, Renderer: s.opts.Renderer, Font: s.opts.Font}
	child := &Surface{app: s.app, parent: s, anchor: anchor, opts: o, tipInfo: &info}
	child.frame = func(u *goi.UI) {
		if err := u.DrawTooltip(*child.tipInfo, goi.Rect{W: u.Width, H: u.Height}); err != nil {
			u.Close()
		}
	}
	child.opts.OnClose = func() {
		if s.tip == child {
			s.tip = nil
			s.tipFallback = true
			s.RequestRedraw()
		}
	}
	s.tip = child
	return s.app.Post(func() {
		if s.tip != child {
			return
		}
		if err := child.show(); err != nil {
			child.finish()
		}
	})
}
