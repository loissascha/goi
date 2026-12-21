//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Video is one layout submission in content pixels, excluding the title bar.
type Video struct {
	ID, Serial int32
	Source     string
	Box, Clip  image.Rectangle
	Play       bool
	Seek       time.Duration
	Detach     func()
}

type VideoState struct {
	Position, Duration                        time.Duration
	Ready, Playing, Buffering, Ended, Seeking bool
	Err                                       error
}

// CoreMedia CMTime. Indefinite and invalid durations are unknown to the UI.
type mediaTime struct {
	Value int64
	Scale int32
	Flags uint32
	Epoch int64
}

func (t mediaTime) duration() time.Duration {
	if t.Scale <= 0 || t.Flags&1 == 0 || t.Flags&28 != 0 || t.Value < 0 {
		return 0
	}
	return time.Duration(float64(t.Value) / float64(t.Scale) * float64(time.Second))
}

var loadVideo = sync.OnceValue(func() error {
	_, err := purego.Dlopen("/System/Library/Frameworks/AVFoundation.framework/AVFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	return err
})

// All AVFoundation objects live on the AppKit thread. A separate masking
// layer clips scrolling content without rescaling the player's full bounds.
type videoSurface struct {
	player, mask, layer     id
	owner, serial           int32
	playing, ended, visible bool
	detach                  func()
	height, scale           float64
	top                     int
	lastClip, lastBox       rect
}

func (w *Window) BeginVideoFrame(f Frame, top int) {
	v := &w.video
	v.height, v.scale, v.top, v.visible = f.Height, f.Scale, top, false
}

func (w *Window) EndVideoFrame() {
	if !w.video.visible {
		w.video.close()
	}
}

func (v *videoSurface) close() {
	if v.player == 0 {
		return
	}
	msg(v.player, "pause")
	msg(v.layer, "setPlayer:", 0)
	msg(v.mask, "removeFromSuperlayer")
	msg(v.layer, "release")
	msg(v.mask, "release")
	msg(v.player, "release")
	v.detach()
	v.player, v.layer, v.mask, v.owner, v.serial = 0, 0, 0, 0, 0
	v.detach, v.playing, v.ended = nil, false, false
	v.lastClip, v.lastBox = rect{}, rect{}
}

func (w *Window) attachVideo(c Video) error {
	if err := loadVideo(); err != nil {
		return err
	}
	var url id
	if filepath.IsAbs(c.Source) {
		url = msg(class("NSURL"), "fileURLWithPath:", str(c.Source))
	} else {
		url = msg(class("NSURL"), "URLWithString:", str(c.Source))
	}
	if url == 0 {
		return errors.New("video: invalid media URL")
	}
	v := &w.video
	v.player = msg(msg(class("AVPlayer"), "alloc"), "initWithURL:", url)
	if v.player == 0 {
		return errors.New("video: could not create AVPlayer")
	}
	v.owner, v.detach = c.ID, c.Detach
	v.mask = msg(class("CALayer"), "new")
	msg(v.mask, "setMasksToBounds:", true)
	// NSImageView inserts its own backing layer after the first setImage:.
	// Keep the native video above it even when the backing image changes.
	msg(v.mask, "setZPosition:", float64(1))
	v.layer = msg(msg(class("AVPlayerLayer"), "playerLayerWithPlayer:", v.player), "retain")
	msg(v.mask, "addSublayer:", v.layer)
	msg(w.view, "setWantsLayer:", true)
	msg(msg(w.view, "layer"), "addSublayer:", v.mask)
	return nil
}

func (v *videoSurface) layout(c Video) {
	s := v.scale
	clip := rect{float64(c.Clip.Min.X) / s, v.height - float64(v.top+c.Clip.Max.Y)/s,
		float64(c.Clip.Dx()) / s, float64(c.Clip.Dy()) / s}
	box := rect{float64(c.Box.Min.X-c.Clip.Min.X) / s, float64(c.Clip.Max.Y-c.Box.Max.Y) / s,
		float64(c.Box.Dx()) / s, float64(c.Box.Dy()) / s}
	if clip == v.lastClip && box == v.lastBox {
		return
	}
	v.lastClip, v.lastBox = clip, box
	tx := class("CATransaction")
	msg(tx, "begin")
	msg(tx, "setDisableActions:", true)
	msg(v.mask, "setFrame:", clip)
	msg(v.layer, "setFrame:", box)
	msg(tx, "commit")
}

func (w *Window) PresentVideo(c Video) VideoState {
	v := &w.video
	if v.owner != c.ID {
		v.close()
		if err := w.attachVideo(c); err != nil {
			return VideoState{Err: err}
		}
	}
	v.visible = true
	v.layout(c)
	item := msg(v.player, "currentItem")
	if msg(item, "status") == 2 || msg(v.player, "status") == 2 {
		e := msg(item, "error")
		if e == 0 {
			e = msg(v.player, "error")
		}
		return VideoState{Err: fmt.Errorf("video: AVFoundation playback error %d", int(msg(e, "code")))}
	}
	if msg(item, "status") != 1 {
		return VideoState{Position: c.Seek}
	}
	s := VideoState{Ready: true, Duration: objc.Send[mediaTime](item, sel("duration")).duration()}
	if v.serial != c.Serial {
		v.serial, v.ended = c.Serial, false
		at := mediaTime{Value: c.Seek.Milliseconds(), Scale: 1000, Flags: 1}
		msg(v.player, "seekToTime:", at)
		s.Seeking = true
	}
	if v.playing != c.Play {
		v.playing = c.Play
		if c.Play {
			msg(v.player, "play")
		} else {
			msg(v.player, "pause")
		}
	}
	s.Position = objc.Send[mediaTime](v.player, sel("currentTime")).duration()
	control := msg(v.player, "timeControlStatus")
	if s.Seeking {
		s.Position = c.Seek
	} else if c.Play && control == 0 && s.Duration > 0 && s.Position >= s.Duration-time.Millisecond {
		v.ended, v.playing = true, false
	}
	s.Playing, s.Buffering, s.Ended = v.playing, v.playing && control == 1, v.ended
	return s
}
