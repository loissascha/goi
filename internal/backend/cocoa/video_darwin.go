//go:build !ios && !sdl3

package cocoa

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/loissascha/goi/internal/backend"
)

type Video = backend.Video
type VideoState = backend.VideoState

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
	audio                   backend.AudioSelection
	audioID                 int
	speed, volume           float32
	player, mask, layer     id
	owner, serial           int32
	playing, ended, visible bool
	detach                  func()
	height, scale           float64
	top                     int
	lastClip, lastBox       rect
	caption                 id
	captionText             string
	captionBounds           rect
	captionScale            float64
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
	msg(v.caption, "release")
	v.caption, v.captionText = 0, ""
	v.audio, v.audioID = backend.AudioSelection{}, 0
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
	msg(v.player, "setPreventsDisplaySleepDuringVideoPlayback:", true)
	v.owner, v.detach = c.ID, c.Detach
	v.speed, v.volume = 1, 1
	v.mask = msg(class("CALayer"), "new")
	msg(v.mask, "setMasksToBounds:", true)
	// Both the AppKit bitmap and the Metal drawable expose the video through
	// a transparent rectangle. Keep captions below application widgets too.
	msg(v.mask, "setZPosition:", float64(-1))
	msg(v.mask, "setBackgroundColor:", msg(msg(class("NSColor"), "blackColor"), "CGColor"))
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
	s := v.update(c)
	text, next := c.Subtitles.At(s.Position)
	if !s.Ready || s.Ended {
		text = ""
	}
	v.showCaption(text)
	s.NextSubtitle = next
	return s
}

func (v *videoSurface) showCaption(value string) {
	if value == "" && v.captionText == "" {
		return
	}
	// Fit the text to the picture, not the letterbox or the cropped viewport.
	picture := v.lastBox
	size := objc.Send[point](msg(v.player, "currentItem"), sel("presentationSize"))
	if size.X > 0 && size.Y > 0 {
		fit := min(picture.W/size.X, picture.H/size.Y)
		picture.X += (picture.W - size.X*fit) / 2
		picture.Y += (picture.H - size.Y*fit) / 2
		picture.W, picture.H = size.X*fit, size.Y*fit
	}
	if v.captionText == value && v.captionBounds == picture && v.captionScale == v.scale {
		return
	}
	v.captionText, v.captionBounds, v.captionScale = value, picture, v.scale
	tx := class("CATransaction")
	msg(tx, "begin")
	defer msg(tx, "commit")
	msg(tx, "setDisableActions:", true)
	if value == "" {
		msg(v.caption, "setHidden:", true)
		return
	}
	if v.caption == 0 {
		v.caption = msg(class("CATextLayer"), "new")
		msg(v.caption, "setAlignmentMode:", str("center"))
		msg(v.caption, "setWrapped:", true)
		msg(v.caption, "setForegroundColor:", msg(msg(class("NSColor"), "whiteColor"), "CGColor"))
		bg := msg(class("NSColor"), "colorWithWhite:alpha:", float64(0), .78)
		msg(v.caption, "setBackgroundColor:", msg(bg, "CGColor"))
		msg(v.caption, "setCornerRadius:", float64(4))
		msg(v.mask, "addSublayer:", v.caption)
	}
	fontSize := max(14, picture.H*.052)
	font := msg(class("NSFont"), "systemFontOfSize:", fontSize)
	attrs := msg(class("NSDictionary"), "dictionaryWithObject:forKey:", font, str("NSFont"))
	content := str(value)
	limit := point{picture.W * .90, picture.H}
	bounds := objc.Send[rect](content, sel("boundingRectWithSize:options:attributes:"), limit, 1, attrs)
	width := min(limit.X, math.Ceil(bounds.W+fontSize))
	height := min(limit.Y, math.Ceil(bounds.H+fontSize*.25))
	msg(v.caption, "setHidden:", false)
	msg(v.caption, "setContentsScale:", v.scale)
	msg(v.caption, "setFont:", font)
	msg(v.caption, "setFontSize:", fontSize)
	msg(v.caption, "setString:", content)
	msg(v.caption, "setFrame:", rect{picture.X + (picture.W-width)/2, picture.Y + picture.H*.06, width, height})
}

func (v *videoSurface) audioSelection(item id, requested int) backend.AudioSelection {
	group := msg(msg(item, "asset"), "mediaSelectionGroupForMediaCharacteristic:", str("AVMediaCharacteristicAudible"))
	if group == 0 {
		return backend.AudioSelection{}
	}
	options := msg(group, "options")
	n := int(msg(options, "count"))
	if len(v.audio.Options) != n {
		v.audio.Options = make([]backend.AudioOption, n)
		for i := range n {
			opt := msg(options, "objectAtIndex:", i)
			v.audio.Options[i] = backend.AudioOption{Label: text(msg(opt, "displayName")), Language: text(msg(opt, "extendedLanguageTag"))}
		}
	}
	if requested != v.audioID && requested > 0 && requested <= n {
		msg(item, "selectMediaOption:inMediaSelectionGroup:", msg(options, "objectAtIndex:", requested-1), group)
		v.audioID = requested
	}
	selected := msg(msg(item, "currentMediaSelection"), "selectedMediaOptionInMediaSelectionGroup:", group)
	v.audio.Selected = 0
	if selected != 0 {
		if index := int(msg(options, "indexOfObject:", selected)); index >= 0 && index < n {
			v.audio.Selected = index + 1
		}
	}
	return v.audio
}

func (v *videoSurface) update(c Video) VideoState {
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
	s.Audio = v.audioSelection(item, c.AudioID)
	if v.serial != c.Serial {
		v.serial, v.ended = c.Serial, false
		at := mediaTime{Value: c.Seek.Milliseconds(), Scale: 1000, Flags: 1}
		msg(v.player, "seekToTime:", at)
		s.Seeking = true
	}
	if v.volume != c.Volume {
		msg(v.player, "setVolume:", c.Volume)
		v.volume = c.Volume
	}
	if v.playing != c.Play || c.Play && v.speed != c.Speed {
		v.playing = c.Play
		if c.Play {
			v.speed = c.Speed
			msg(v.player, "setRate:", c.Speed)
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
