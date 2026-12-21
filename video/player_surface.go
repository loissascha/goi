//go:build (js || (linux && !android) || (windows && amd64) || (darwin && !ios)) && !sdl3 && !gogpu

package video

import (
	"image"
	"math"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/backend"
)

const supported = true

func drawCaption(u *goi.UI, box image.Rectangle, text string, w, h float32) {
	scale := u.Scale()
	cx, cy := float32(box.Min.X+box.Max.X)/(2*scale), float32(box.Min.Y+box.Max.Y)/(2*scale)
	size := max(float32(14), h*.052)
	style := goi.LabelStyle{Text: goi.Color{R: 255, G: 255, B: 255, A: 255}, Align: goi.AlignCenter, FontSize: size, Wrap: true}
	b := u.MeasureText(text, style)
	b.W = min(w*.9, b.W+size)
	b.X, b.Y = cx-b.W/2, cy+h*.44-b.H
	u.DrawRect(b, goi.Color{A: 200}, 4)
	u.DrawText(text, b, style)
}

func (p *Player) present(u *goi.UI, r *goi.Renderer, b goi.Rect) {
	px := func(v float32) int { return int(math.Round(float64(v * u.Scale()))) }
	box := image.Rect(px(b.X), px(b.Y), px(b.X+b.W), px(b.Y+b.H))
	clip := box.Intersect(r.ClipPixels())
	if clip.Empty() {
		return
	}
	r.ClearVideo(clip)
	c := backend.Video{
		AudioID: p.audioID,
		ID:      p.id, Source: p.source, Box: box, Clip: clip,
		Play: p.play, Seek: p.seek, Serial: p.serial, Detach: p.detach,
		Subtitles: p.activeTrack(),
		Volume:    p.volume, Speed: p.speed,
	}
	s := presentSurface(p, u, r, c)
	p.audio = s.Audio
	p.state = State{Position: s.Position, Duration: s.Duration, Ready: s.Ready,
		Playing: s.Playing, Buffering: s.Buffering, Ended: s.Ended, Err: s.Err}
	if s.Err != nil || s.Ended || s.Interrupted {
		p.play = false
	} else if !s.EventDriven && (!s.Ready || p.play || s.Seeking) {
		// Native layers present independently. Only refresh the transport UI.
		u.RequestRedrawAfter(150 * time.Millisecond)
	}
	if s.Playing && !s.Buffering && s.NextSubtitle > 0 {
		u.RequestRedrawAfter(max(time.Millisecond, time.Duration(float64(s.NextSubtitle)/float64(p.speed))))
	}
}

func (p *Player) detach() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id != 0 {
		p.play = false
		if p.state.Ready {
			p.seekTo(p.state.Position)
		}
		p.state.Playing, p.state.Ready, p.state.Buffering = false, false, false
	}
}
