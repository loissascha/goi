package video

import "time"

// Commands shared with GoiVideo.java. Apply to requested state, not the last
// decoder report: several buttons may arrive before the next layout.
const (
	mediaPlay = iota + 1
	mediaPause
	mediaToggle
	mediaSeek
	mediaSkip
)

func (p *Player) transport(action, milliseconds int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id == 0 {
		return
	}
	switch action {
	case mediaPlay, mediaPause, mediaToggle:
		p.setPlayingLocked(action == mediaPlay || action == mediaToggle && !p.play)
	case mediaSeek:
		p.seekTo(time.Duration(milliseconds) * time.Millisecond)
	case mediaSkip:
		p.seekTo(p.state.Position + time.Duration(milliseconds)*time.Millisecond)
	default:
		return
	}
	p.wake.RequestRedraw()
}
