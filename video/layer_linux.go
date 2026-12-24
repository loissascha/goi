//go:build !android && !sdl3

package video

import (
	"errors"
	"image"
	"image/color"
	"sync/atomic"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/render"
)

type linuxLayer struct {
	p            *Player
	notify, done chan struct{}
	hidden       atomic.Bool
	silent       bool
	nativeIdle   bool
	// Protected by p.mu. The renderer borrows front until the next layout.
	front, pending, spare *image.RGBA
	sequence              uint64
}

var black = func() *image.RGBA {
	p := image.NewRGBA(image.Rect(0, 0, 1, 1))
	p.SetRGBA(0, 0, color.RGBA{A: 255})
	return p
}()

func (l *linuxLayer) Suspend(hidden bool) {
	l.hidden.Store(hidden)
	select {
	case l.notify <- struct{}{}:
	default:
	}
}

// Some desktops deliver XF86 keysyms directly instead of routing through MPRIS.
func (l *linuxLayer) MediaKey(sym uint32, repeat bool) {
	switch sym {
	case 0x1008ff14: // AudioPlay (also Play/Pause)
		if !repeat {
			l.p.transport(mediaToggle, 0)
		}
	case 0x1008ff31: // AudioPause
		l.p.Pause()
	case 0x1008ff15: // AudioStop
		l.p.Pause()
		l.p.Seek(0)
	case 0x1008ff3e: // AudioRewind
		l.p.transport(mediaSkip, -10000)
	case 0x1008ff97: // AudioForward
		l.p.transport(mediaSkip, 10000)
	}
}

func (l *linuxLayer) Close() {
	p := l.p
	p.mu.Lock()
	if p.notify == l.notify {
		p.notify = nil
		close(l.notify)
	}
	p.mu.Unlock()
	<-l.done
	p.detach()
}

func presentSurface(p *Player, u *goi.UI, r *goi.Renderer, c backend.Video) backend.VideoState {
	if !r.VideoAvailable() {
		return backend.VideoState{Err: errors.New("video: requires a live Linux window")}
	}
	l, _ := r.Video.(*linuxLayer)
	if l == nil || l.p != p {
		if p.notify != nil {
			return backend.VideoState{Err: errors.New("video: already attached to another window")}
		}
		l = &linuxLayer{p: p, notify: make(chan struct{}, 1), done: make(chan struct{}), nativeIdle: r.SurfaceIdle}
		p.notify = l.notify
		r.ShowVideo(l)
		go l.run()
	} else {
		r.ShowVideo(l)
	}
	if l.pending != nil {
		l.spare, l.front, l.pending = l.front, l.pending, nil
		l.sequence++
	}
	s := p.state
	r.KeepAwake = c.Play && s.Ready && !s.Ended && s.Err == nil
	if pic := l.front; pic != nil {
		box := fitPicture(c.Box, pic.Rect.Size())
		r.VideoFrame(render.VideoFrame{Pixels: pic, Box: box, Sequence: l.sequence})
		if text, _ := c.Subtitles.At(s.Position); text != "" && !s.Ended {
			drawCaption(u, box, text, float32(box.Dx())/u.Scale(), float32(box.Dy())/u.Scale())
		}
	} else {
		r.VideoFrame(render.VideoFrame{Pixels: black, Box: c.Box})
	}
	return backend.VideoState{EventDriven: true, Audio: p.audio, Position: s.Position, Duration: s.Duration,
		Ready: s.Ready, Playing: s.Playing, Buffering: s.Buffering, Ended: s.Ended, Err: s.Err}
}

func fitPicture(box image.Rectangle, size image.Point) image.Rectangle {
	scale := min(float64(box.Dx())/float64(size.X), float64(box.Dy())/float64(size.Y))
	w, h := max(1, int(float64(size.X)*scale+.5)), max(1, int(float64(size.Y)*scale+.5))
	return image.Rect(0, 0, w, h).Add(box.Min.Add(image.Pt((box.Dx()-w)/2, (box.Dy()-h)/2)))
}

func (l *linuxLayer) run() {
	defer close(l.done)
	p := l.p
	var d *decoder
	var session *mediaSession
	var attempted bool
	defer func() {
		if session != nil {
			session.conn.Close()
		}
	}()
	var dst *image.RGBA
	var lastWake time.Time
	defer func() {
		if d != nil {
			d.close()
		}
	}()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case _, ok := <-l.notify:
			if !ok {
				return
			}
		case <-timer.C:
		}
		p.mu.Lock()
		if p.id == 0 || p.notify != l.notify {
			p.mu.Unlock()
			return
		}
		if l.hidden.Load() && !p.background {
			if d != nil {
				p.play = false
				p.seekTo(p.state.Position)
				p.state.Playing, p.state.Ready, p.state.Buffering = false, false, false
				p.mu.Unlock()
				d.close()
				d = nil
				if session != nil {
					session.conn.Close()
					session = nil
				}
				attempted = false
			} else {
				p.mu.Unlock()
			}
			continue
		}
		c := backend.Video{ID: p.id, Source: p.source, Play: p.play, Seek: p.seek, Serial: p.serial,
			Speed: p.speed, Volume: p.volume, AudioID: p.audioID}
		p.mu.Unlock()

		var err error
		if d == nil {
			d = new(decoder)
			err = d.open(c.Source, l.silent)
		}
		if err == nil {
			err = d.update(c)
		}
		var pic *image.RGBA
		if err == nil && (!l.hidden.Load() || !d.state.Playing) {
			pic, err = d.picture(dst)
		}
		s := d.state
		p.mu.Lock()
		if p.id == 0 || p.notify != l.notify {
			p.mu.Unlock()
			return
		}
		if pic != nil {
			dst = l.pending
			if dst == nil {
				dst, l.spare = l.spare, nil
			}
			l.pending = pic
		}
		if err != nil || c.Serial == p.serial {
			p.audio = s.Audio
			p.state = State{Position: s.Position, Duration: s.Duration, Ready: s.Ready, Playing: s.Playing,
				Ended: s.Ended, Buffering: s.Buffering, Err: err}
			if err != nil || s.Ended {
				p.play, p.state.Playing, p.state.Buffering = false, false, false
			}
		}
		if !l.hidden.Load() && (pic != nil || err != nil || !s.Playing && !s.Buffering || s.Ended || time.Since(lastWake) >= 150*time.Millisecond) {
			lastWake = time.Now()
			p.wake.RequestRedraw()
		}
		preview := l.pending == nil && l.front == nil
		active := p.play && p.state.Ready && !p.state.Ended && !l.hidden.Load()
		p.mu.Unlock()
		if err != nil {
			return
		}
		if s.Ready && !attempted && !l.silent {
			session = openSession(p, c.ID, d.seekable)
			attempted = true
		}
		session.publish()
		if session != nil && !l.nativeIdle {
			session.inhibitIdle(active)
		}
		if l.hidden.Load() && s.Playing {
			timer.Reset(150 * time.Millisecond)
		} else if s.Buffering || c.Play && !s.Ended || !s.Ready || s.Playing || preview && !s.Ended {
			timer.Reset(10 * time.Millisecond)
		}
	}
}
