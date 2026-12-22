package main

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"sync/atomic"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/examples"
	"github.com/loissascha/goi/sound"
	"github.com/loissascha/goi/video"
)

type media struct {
	volume             float32
	background, repeat bool
	clip               *sound.Sound
	stream             *sound.Stream
	input              *sound.Input
	peak               atomic.Int32
	frames             atomic.Int64
	level              float32
	done               chan error
	player             *video.Player
}

func (m *media) stopMedia() {
	if m.clip != nil {
		m.clip.Close()
		m.clip = nil
	}
	if m.stream != nil {
		m.stream.Close()
		m.stream = nil
	}
	if m.input != nil {
		m.input.Close()
		m.input = nil
	}
	if m.done != nil {
		<-m.done
		m.done = nil
	}
	if m.player != nil {
		m.player.Close()
		m.player = nil
	}
}

func (m *media) gain(u *goi.UI) {
	u.Label(fmt.Sprintf("Volume   %.0f%%", m.volume*100))
	if u.Slider("volume", &m.volume, 0, 1) {
		if m.clip != nil {
			m.clip.SetVolume(m.volume)
		}
		if m.stream != nil {
			m.stream.SetVolume(m.volume)
		}
		if m.player != nil {
			m.player.SetVolume(m.volume)
		}
	}
	u.Describe("volume", goi.Accessible{Name: "Volume"})
}

func (m *media) playClip() error {
	data, err := examples.Media.ReadFile("sound/chime.wav")
	if err != nil {
		return err
	}
	m.clip, err = sound.LoadBytes(data)
	if err != nil {
		return err
	}
	m.clip.SetVolume(m.volume)
	m.clip.SetLoop(m.repeat)
	if err = m.clip.SetBackgroundPlayback(m.background); err != nil {
		return err
	}
	return m.clip.Play()
}

func (m *media) playStream() error {
	open := sound.NewStream
	if m.background {
		open = sound.NewBackgroundStream
	}
	s, err := open(sound.StreamOptions{SampleRate: 48000, Channels: 2})
	if err != nil {
		return err
	}
	s.SetVolume(m.volume)
	m.stream = s
	m.done = make(chan error, 1)
	go func(done chan error) {
		// 10 ms holds exactly three cycles of the test tone.
		var block [960]int16
		for i := 0; i < 480; i++ {
			v := int16(5000 * math.Sin(2*math.Pi*300*float64(i)/48000))
			block[2*i], block[2*i+1] = v, v
		}
		for {
			if _, err := s.Write(context.Background(), block[:]); err != nil {
				done <- err
				return
			}
		}
	}(m.done)
	return nil
}

func (a *lab) audio(u *goi.UI) {
	a.gain(u)
	if a.clip != nil && !a.clip.Playing() {
		a.msg = "Chime stopped"
		if err := a.clip.Err(); err != nil {
			a.msg = err.Error()
		}
		a.stopMedia()
	}
	if a.stream != nil {
		select {
		case <-a.stream.Done():
			a.msg = "Stream stopped"
			if err := a.stream.Err(); err != nil {
				a.msg = err.Error()
			}
			a.stopMedia()
		default:
		}
	}
	if a.clip != nil || a.stream != nil {
		if a.clip != nil {
			u.Label("Chime · " + a.clip.Position().Round(time.Millisecond).String())
		} else {
			u.Label(fmt.Sprintf("%d frames · %d underruns", a.stream.SubmittedFrames(), a.stream.Underruns()))
		}
		if u.Button("stop", "Stop audio") {
			a.stopMedia()
			a.msg = "Stopped"
		}
		return
	}
	if sound.BackgroundPlaybackSupported() {
		u.Checkbox("background", "Continue audio in background", &a.background)
	}
	u.Checkbox("repeat", "Repeat chime", &a.repeat)
	var err error
	if u.Button("chime", "Play chime") {
		a.msg = ""
		err = a.playClip()
	} else if u.Button("stream", "Stream 300 Hz tone") {
		a.msg = ""
		err = a.playStream()
	}
	if err != nil {
		a.stopMedia()
		a.msg = err.Error()
	}
}

func (m *media) listen(in *sound.Input, done chan error) {
	var block [480]int16
	for {
		n, err := in.Read(context.Background(), block[:])
		if err != nil {
			done <- err
			return
		}
		m.frames.Add(int64(n))
		var peak int32
		for _, s := range block[:n] {
			peak = max(peak, int32(s), -int32(s))
		}
		for old := m.peak.Load(); old < peak; old = m.peak.Load() {
			if m.peak.CompareAndSwap(old, peak) {
				break
			}
		}
	}
}

func (a *lab) meter(u *goi.UI) {
	if a.input == nil {
		if u.Button("listen", "Start microphone") {
			in, err := sound.NewInput(sound.InputOptions{SampleRate: 48000, Channels: 1})
			if err != nil {
				a.msg = err.Error()
				return
			}
			a.msg = ""
			a.input = in
			a.frames.Store(0)
			a.peak.Store(0)
			a.media.level = 0
			a.done = make(chan error, 1)
			go a.listen(in, a.done)
		}
		return
	}
	select {
	case err := <-a.done:
		a.done = nil
		a.stopMedia()
		if err != nil {
			a.msg = err.Error()
		}
		return
	default:
	}
	a.media.level = max(a.media.level*.93, float32(a.peak.Swap(0))/32768)
	u.Progress(a.media.level)
	u.Label(fmt.Sprintf("%d frames · %d dropped", a.frames.Load(), a.input.DroppedFrames()))
	if u.Button("stop", "Stop microphone") {
		a.stopMedia()
		a.msg = "Microphone released"
	}
}

func (a *lab) movie(u *goi.UI) {
	if a.player == nil {
		if u.Button("load", "Load test clip") {
			a.msg = ""
			if err := a.loadMovie(); err != nil {
				a.stopMedia()
				a.msg = err.Error()
			}
		}
		return
	}
	p := a.player
	video.View(u, p, min(230, u.Width*.55))
	video.Controls(u, "player", p)
	if video.BackgroundPlaybackSupported() && u.Checkbox("background", "Continue audio in background", &a.background) {
		if err := p.SetBackgroundPlayback(a.background); err != nil {
			a.msg = err.Error()
		}
	}
	a.gain(u)
	speed := p.State().Speed
	u.Label(fmt.Sprintf("Speed   %.2f×", speed))
	if u.Slider("speed", &speed, .5, 2, goi.SliderOptions{Step: .25}) {
		p.SetSpeed(speed)
	}
	if u.Button("close", "Close video") {
		a.stopMedia()
	}
}

func (a *lab) loadMovie() error {
	data, err := examples.Media.ReadFile("video/check.mp4")
	if err != nil {
		return err
	}
	a.player, err = video.OpenReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	a.player.SetVolume(a.volume)
	for id, file := range map[string]string{"en": "english.vtt", "de": "german.srt"} {
		b, err := examples.Media.ReadFile("video/" + file)
		if err != nil {
			return err
		}
		if err = a.player.AddSubtitle(video.Subtitle{ID: id, Label: id, Language: id, Data: b}); err != nil {
			return err
		}
	}
	return a.player.SetBackgroundPlayback(a.background)
}
