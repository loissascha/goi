package video

import (
	"fmt"
	"time"

	"github.com/loissascha/goi"
)

// Controls draws a status line, playback buttons and a seek slider.
// Applications can instead build their own controls from Player.State.
func Controls(u *goi.UI, id string, p *Player) {
	u.Scope(id, func(u *goi.UI) {
		s := p.State()
		label, state := "Play", "Paused"
		switch {
		case s.Err != nil:
			u.Label(s.Err.Error())
			return
		case !s.Ready:
			state = "Preparing"
		case s.Ended:
			label, state = "Replay", "Finished"
		case s.Playing:
			label, state = "Pause", "Playing"
		}
		if s.Buffering {
			state = "Buffering"
		}
		status := fmt.Sprintf("%s   %.1f / %.1f s", state, s.Position.Seconds(), s.Duration.Seconds())
		if tracks := p.Subtitles(); len(tracks) > 0 {
			// A cycling button keeps the selector outside the native picture,
			// including on TVs where a popup would overlap the video.
			label, next := "Off", 0
			for i, t := range tracks {
				if t.ID == s.SubtitleID {
					label, next = t.Label, i+1
					break
				}
			}
			if s.SubtitleLoading {
				label += "…"
			}
			if s.SubtitleErr != nil {
				status = s.SubtitleErr.Error()
			}
			info := u.Columns(2)
			info[0].Label(status)
			if info[1].Button("subtitles", "Subtitles: "+label) {
				id := ""
				if next < len(tracks) {
					id = tracks[next].ID
				}
				p.SelectSubtitle(id)
			}
		} else {
			u.Label(status)
		}
		row := u.Columns(3)
		if row[0].Button("play", label) {
			if s.Playing {
				p.Pause()
			} else {
				p.Play()
			}
		}
		if row[1].Button("back", "-5 s") {
			p.Seek(s.Position - 5*time.Second)
		}
		if row[2].Button("forward", "+5 s") {
			p.Seek(s.Position + 5*time.Second)
		}
		at := float32(s.Position.Seconds())
		if s.Duration > 0 && u.Slider("position", &at, 0, float32(s.Duration.Seconds()), goi.SliderOptions{Step: 1}) {
			p.Seek(time.Duration(float64(at) * float64(time.Second)))
		}
	})
}
