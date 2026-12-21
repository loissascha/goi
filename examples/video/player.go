package main

import (
	"fmt"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/video"
)

type playerUI struct {
	audioOpen                            bool
	volumeOpen                           bool
	expanded, focusPlay, captions, rates bool
	activity                             uint64
	hideAt                               time.Time
	beforeMute                           float32
}

func clock(t time.Duration) string {
	s := int(t / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func (c *playerUI) draw(u *goi.UI, p *video.Player) {
	s := p.State()
	now := u.Now()
	if c.activity != u.InputActivity() || !s.Playing || s.Buffering || c.captions || c.rates || c.volumeOpen || c.audioOpen || s.SubtitleErr != nil || c.hideAt.IsZero() {
		c.activity = u.InputActivity()
		c.hideAt = now.Add(3 * time.Second)
	}
	toggle := func() {
		if s.Playing {
			p.Pause()
		} else {
			p.Play()
		}
	}
	mute := func() {
		if s.Volume > 0 {
			c.beforeMute = s.Volume
			p.SetVolume(0)
		} else {
			if c.beforeMute == 0 {
				c.beforeMute = 1
			}
			p.SetVolume(c.beforeMute)
		}
	}
	window := u.Window()
	full := window.State().Fullscreen
	restore := func() {
		if full {
			window.SetFullscreen(false)
		}
		c.expanded = false
		u.RequestRedraw()
	}
	if u.Shortcut(goi.ModNone, goi.KeyEscape) {
		if full {
			window.SetFullscreen(false)
		} else {
			restore()
		}
	}
	if u.KeyPressed('F') {
		window.SetFullscreen(!full)
	}
	if u.KeyPressed('M') {
		mute()
	}
	if u.KeyPressed('K') || u.Shortcut(goi.ModNone, goi.KeySpace) {
		toggle()
	}
	if u.KeyPressed('J') {
		p.Seek(s.Position - 10*time.Second)
	}
	if u.KeyPressed('L') {
		p.Seek(s.Position + 10*time.Second)
	}
	if !now.Before(c.hideAt) {
		if full {
			window.HideCursor()
		}
		c.focusPlay = true
		return
	}
	if s.Playing {
		u.RequestRedrawAt(c.hideAt)
	}
	if c.focusPlay {
		u.Focus("play")
		c.focusPlay = false
	}
	u.Theme.Surface = goi.Color{R: 24, G: 30, B: 42, A: 216}
	u.Theme.Radius = 14
	h, g := u.Theme.Height, u.Theme.Gap
	compact := u.AvailableWidth() < 680
	top := goi.PanelStyle{Padding: 8, Background: goi.LinearGradient(goi.Color{A: 220}, goi.Color{A: 110})}
	u.Panel(top, func(panel *goi.UI) {
		var back, volume, rate, sub, screen *goi.UI
		narrow := panel.AvailableWidth() < 460
		if compact {
			row := panel.Columns(2)
			back, screen = row[0], row[1]
		} else {
			row := panel.Split(goi.Fixed(106), goi.Flex(2), goi.Fixed(112), goi.Flex(1), goi.Fixed(136))
			back, volume, rate, sub, screen = row[0], row[1], row[2], row[3], row[4]
		}
		if back.Button("restore", "Restore") {
			restore()
		}
		label := "Fullscreen"
		if full {
			label = "Exit full"
		}
		if screen.Button("screen", label) {
			window.SetFullscreen(!full)
		}
		if narrow {
			// Give the audio controls a full row on phone-sized screens.
			row := panel.Columns(2)
			rate, sub = row[0], row[1]
		} else if compact {
			row := panel.Split(goi.Flex(1), goi.Fixed(92), goi.Flex(1))
			volume, rate, sub = row[0], row[1], row[2]
		}
		opts := goi.SelectOptions{Mode: goi.SelectPopup}
		speeds := []float32{.5, .75, 1, 1.25, 1.5, 2}
		selected := 2
		for i, speed := range speeds {
			if speed == s.Speed {
				selected = i
			}
		}
		if rate.Select("rate", "Speed", []string{"0.5x", "0.75x", "1x", "1.25x", "1.5x", "2x"}, &selected, &c.rates, opts) {
			p.SetSpeed(speeds[selected])
		}
		tracks := p.Subtitles()
		names := []string{"CC: Off"}
		index := 0
		for i, t := range tracks {
			names = append(names, "CC: "+t.Label)
			if t.ID == s.SubtitleID {
				index = i + 1
			}
		}
		if len(tracks) > 0 && sub.Select("captions", "Subtitles", names, &index, &c.captions, opts) {
			id := ""
			if index > 0 {
				id = tracks[index-1].ID
			}
			p.SelectSubtitle(id)
		}
		if narrow {
			volume = panel
		}
		vol := volume.Split(goi.Fixed(78), goi.Flex(1))
		label = "Mute"
		if s.Volume == 0 {
			label = "Unmute"
		}
		if vol[0].Button("mute", label) {
			mute()
		}
		// Keep Left/Right for toolbar navigation until the user chooses
		// Volume. The timeline already has its own row.
		level := fmt.Sprintf("%.0f%%", s.Volume*100)
		if vol[1].AvailableWidth() >= 128 {
			level = "Volume: " + level
		}
		if vol[1].Button("volume", level) {
			c.volumeOpen = true
		}
		vol[1].Popover("volume", &c.volumeOpen, func(pop *goi.UI) {
			v := s.Volume
			if pop.Slider("gain", &v, 0, 1, goi.SliderOptions{Step: .05}) {
				p.SetVolume(v)
			}
			if pop.Button("done", fmt.Sprintf("Done  ·  %.0f%%", v*100)) {
				c.volumeOpen = false
			}
		}, goi.PopoverOptions{Width: 320, Height: 2*h + g + 20})
		if audio := p.AudioTracks(); len(audio) > 1 {
			panel.Center(320, func(row *goi.UI) {
				names := make([]string, len(audio))
				current := -1
				for i, a := range audio {
					names[i] = fmt.Sprintf("Audio %d: %s", a.ID, a.Label)
					if a.ID == s.AudioTrackID {
						current = i
					}
				}
				if row.Select("audio", "Audio", names, &current, &c.audioOpen, opts) && current >= 0 {
					p.SelectAudioTrack(audio[current].ID)
				}
			})
		}
	})
	if s.Err != nil {
		u.Label(s.Err.Error())
		return
	}
	if s.AudioTrackErr != nil {
		u.Label(s.AudioTrackErr.Error())
	}
	if s.SubtitleErr != nil {
		u.Label(s.SubtitleErr.Error())
	} else if s.SubtitleLoading {
		u.Label("Loading subtitles…")
	}
	u.Space((u.AvailableHeight() - h*2 - g) / 2)
	u.Center(364, func(row *goi.UI) {
		cols := row.Split(goi.Flex(1), goi.Flex(1.4), goi.Flex(1))
		if cols[0].Button("back", "−10 s", goi.ButtonStyle{Align: goi.AlignCenter}) {
			p.Seek(s.Position - 10*time.Second)
		}
		label := "Play"
		switch {
		case s.Ended:
			label = "Replay"
		case s.Playing:
			label = "Pause"
		case !s.Ready:
			label = "Preparing"
		}
		if cols[1].Button("play", label, goi.ButtonStyle{Background: goi.Solid(row.Theme.Accent), Text: goi.Color{A: 255}, HoverText: row.Theme.Text, Align: goi.AlignCenter, Radius: 20}) {
			toggle()
		}
		if cols[2].Button("forward", "+10 s", goi.ButtonStyle{Align: goi.AlignCenter}) {
			p.Seek(s.Position + 10*time.Second)
		}
	})
	u.Space(u.AvailableHeight() - h)
	u.Panel(goi.PanelStyle{Background: goi.Solid(goi.Color{A: 178}), PaddingX: 10}, func(panel *goi.UI) {
		row := panel.Split(goi.Fixed(84), goi.Flex(1), goi.Fixed(84))
		status := clock(s.Position)
		if s.Buffering {
			status = "Buffering"
		}
		row[0].Label(status)
		if s.Duration > 0 {
			pos := float32(s.Position.Seconds())
			if row[1].Slider("seek", &pos, 0, float32(s.Duration.Seconds())) {
				p.Seek(time.Duration(float64(pos) * float64(time.Second)))
			}
		}
		row[2].Label(clock(s.Duration), goi.LabelStyle{Align: goi.AlignRight})
	})
	if u.State("seek").Pressed {
		c.hideAt = now.Add(3 * time.Second)
	}
}
