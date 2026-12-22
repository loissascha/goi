//go:build (android || ios) && cgo && !gogpu && !sdl3

package video

import (
	"fmt"
	"image"
	"math"
	"runtime"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/backend/mobile"
)

const supported = true

func (p *Player) present(u *goi.UI, r *goi.Renderer, b goi.Rect) {
	scale := u.Scale()
	px := func(v float32) int { return int(math.Round(float64(v * scale))) }
	box := image.Rect(px(b.X), px(b.Y), px(b.X+b.W), px(b.Y+b.H))
	r.ClearVideo(box)
	v := p.command()
	v.Box, v.Clip, v.Source = box, box.Intersect(r.ClipPixels()), p.source
	mobile.PresentVideo(v, p.report, p.transport, p.reportAudio, p.backgroundCommand)
}

func (p *Player) backgroundCommand() mobile.Video {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.command()
}

func (p *Player) command() mobile.Video {
	return mobile.Video{
		Background: p.background,
		AudioID:    p.audioID,
		ID:         p.id,
		Play:       p.play, Seek: int32(p.seek.Milliseconds()), Serial: p.serial,
		Subtitles: p.activeTrack(),
		Volume:    p.volume, Speed: p.speed,
	}
}

func (p *Player) reportAudio(a backend.AudioSelection) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id == 0 {
		return
	}
	p.audio = a
	if a.Err != nil {
		p.audioID = 0
	}
	p.wake.RequestRedraw()
}

func (p *Player) report(flags, position, duration, code int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id == 0 {
		return
	}
	if position < 0 {
		position = int(p.state.Position.Milliseconds())
	}
	p.state = State{
		Ready: flags&1 != 0, Playing: flags&2 != 0, Buffering: flags&4 != 0,
		Ended: flags&8 != 0, Position: time.Duration(position) * time.Millisecond,
		Duration: time.Duration(max(0, duration)) * time.Millisecond,
	}
	if code != 0 {
		p.state.Err = fmt.Errorf("video: %s playback error %d", runtime.GOOS, code)
	}
	if flags&16 != 0 || p.state.Ended || code != 0 {
		p.play = false
		if flags&16 != 0 {
			p.seekTo(p.state.Position)
		}
	}
	p.wake.RequestRedraw()
}
