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
		tracks, audio := p.Subtitles(), p.AudioTracks()
		n := 1
		if len(tracks) > 0 {
			n++
		}
		if len(audio) > 1 {
			n++
		}
		info := u.Columns(n)
		if len(audio) > 1 {
			label, next := "Default", 0
			for i, a := range audio {
				if a.ID == s.AudioTrackID {
					label, next = a.Label, (i+1)%len(audio)
				}
			}
			if info[1].Button("audio", "Audio: "+label) {
				p.SelectAudioTrack(audio[next].ID)
			}
		}
		if s.AudioTrackErr != nil {
			status = s.AudioTrackErr.Error()
		}
		if len(tracks) > 0 {
			// A single cycling button also works with a TV remote.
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
			if info[n-1].Button("subtitles", "Subtitles: "+label) {
				id := ""
				if next < len(tracks) {
					id = tracks[next].ID
				}
				p.SelectSubtitle(id)
			}
		}
		info[0].Label(status)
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
