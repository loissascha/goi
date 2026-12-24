//go:build !sdl3

package web

import (
	"fmt"
	"math"
	"syscall/js"
	"time"

	"github.com/loissascha/goi/internal/backend"
)

// Keep decoded frames in the browser compositor. The fixed underlay tracks
// the canvas, leaving pointer input to Goi except for a gesture retry.
type videoSurface struct {
	audioID                     int
	host, media, retry, caption js.Value
	listener                    js.Func
	owner, serial               int32
	visible, playing            bool
	interrupted                 bool
	wake                        *js.Value
	detach                      func()
}

var videoEvents = []string{"loadedmetadata", "loadeddata", "durationchange", "timeupdate", "playing",
	"pause", "ended", "waiting", "seeked", "error", "goiplayblocked"}

func (v *videoSurface) audioEvents(method string) {
	if tracks := v.media.Get("audioTracks"); tracks.Truthy() {
		for _, name := range []string{"addtrack", "removetrack", "change"} {
			tracks.Call(method, name, v.listener)
		}
	}
}

func (v *videoSurface) audioSelection(requested int) backend.AudioSelection {
	var audio backend.AudioSelection
	tracks := v.media.Get("audioTracks")
	if !tracks.Truthy() {
		return audio
	}
	n := tracks.Length()
	if requested > 0 && requested <= n && v.audioID != requested {
		tracks.Index(requested-1).Set("enabled", true)
		for i := range n {
			if i != requested-1 && tracks.Index(i).Get("enabled").Bool() {
				tracks.Index(i).Set("enabled", false)
			}
		}
		v.audioID = requested
	}
	for i := range n {
		t := tracks.Index(i)
		audio.Options = append(audio.Options, backend.AudioOption{Label: t.Get("label").String(), Language: t.Get("language").String()})
		if t.Get("enabled").Bool() {
			audio.Selected = i + 1
		}
	}
	return audio
}

func (v *videoSurface) close() {
	if v.owner == 0 {
		return
	}
	v.inhibitIdle(false)
	for _, name := range videoEvents {
		v.media.Call("removeEventListener", name, v.listener)
	}
	v.retry.Call("removeEventListener", "click", v.listener)
	v.audioEvents("removeEventListener")
	js.Global().Call("removeEventListener", "scroll", v.listener, true)
	v.listener.Release()
	v.media.Call("pause")
	v.media.Call("removeAttribute", "src")
	v.media.Call("load")
	v.host.Call("remove")
	v.retry.Call("remove")
	v.detach()
	*v = videoSurface{}
}

// Each visible play interval owns its promise. A late grant after pause,
// replacement or tab hiding must release itself, never a newer request.
func (v *videoSurface) inhibitIdle(active bool) {
	if active == (v.wake != nil) {
		return
	}
	if !active {
		if v.wake.Truthy() {
			v.wake.Call("release")
		}
		v.wake = nil
		return
	}
	api := js.Global().Get("navigator").Get("wakeLock")
	if !api.Truthy() {
		return
	}
	request := new(js.Value)
	v.wake = request
	var granted, denied js.Func
	done := func() {
		granted.Release()
		denied.Release()
	}
	granted = js.FuncOf(func(_ js.Value, args []js.Value) any {
		defer done()
		if v.wake == request {
			*request = args[0]
		} else {
			args[0].Call("release")
		}
		return nil
	})
	denied = js.FuncOf(func(js.Value, []js.Value) any {
		done() // Browser policy can deny the request. Retry on the next play.
		return nil
	})
	api.Call("request", "screen").Call("then", granted, denied)
}

func (v *videoSurface) start() {
	v.retry.Set("hidden", true)
	// Keep the promise handler entirely in JS: a pending play can reject
	// after the view (and its Go callback) has already been released.
	failed := js.Global().Get("Event").New("goiplayblocked")
	handler := v.media.Get("dispatchEvent").Call("bind", v.media, failed)
	v.media.Call("play").Call("catch", handler)
}

func (w *Window) attachVideo(c backend.Video) {
	g := js.Global()
	doc := g.Get("document")
	v := &w.video
	v.owner, v.detach = c.ID, c.Detach
	v.host = doc.Call("createElement", "div")
	v.host.Get("style").Set("cssText", "position:fixed;z-index:-1;background:black;pointer-events:none;display:grid;place-items:center;overflow:hidden")
	v.media = doc.Call("createElement", "video")
	v.media.Set("playsInline", true)
	v.media.Set("preload", "auto")
	v.media.Get("style").Set("cssText", "position:absolute;inset:0;width:100%;height:100%;object-fit:contain")
	v.retry = doc.Call("createElement", "button")
	v.retry.Set("textContent", "Click to play")
	v.retry.Set("hidden", true)
	v.retry.Get("style").Set("cssText", "position:fixed;transform:translate(-50%,-50%);pointer-events:auto;font:inherit;padding:0.6em 1em")
	v.caption = doc.Call("createElement", "div")
	v.caption.Set("className", "goi-subtitles")
	v.caption.Get("style").Set("cssText", "position:absolute;max-width:90%;white-space:pre-line;overflow-wrap:anywhere;text-align:center;line-height:1.25;color:white;background:rgba(0,0,0,.78);padding:.1em .35em;border-radius:.2em")
	v.caption.Set("hidden", true)
	v.host.Call("append", v.media, v.caption)
	doc.Get("body").Call("append", v.host, v.retry)
	v.listener = js.FuncOf(func(_ js.Value, args []js.Value) any {
		switch args[0].Get("type").String() {
		case "playing":
			v.inhibitIdle(!doc.Get("hidden").Bool() && !v.media.Get("paused").Bool() &&
				!v.media.Get("ended").Bool() && !v.media.Get("error").Truthy())
		case "error", "ended":
			v.inhibitIdle(false)
		case "pause":
			v.inhibitIdle(false)
			// A browser media key can pause independently of Goi controls.
			v.interrupted = v.playing && v.media.Get("paused").Bool() && !v.media.Get("ended").Bool()
		case "goiplayblocked":
			// Some browsers require play() directly in the gesture rather
			// than in Goi's next animation frame.
			if v.playing && v.media.Get("paused").Bool() && !v.media.Get("error").Truthy() {
				v.retry.Set("hidden", false)
			}
		case "click":
			v.start()
			w.focus()
		}
		w.invalidate()
		return nil
	})
	for _, name := range videoEvents {
		v.media.Call("addEventListener", name, v.listener)
	}
	v.retry.Call("addEventListener", "click", v.listener)
	v.audioEvents("addEventListener")
	g.Call("addEventListener", "scroll", v.listener, true)
	v.media.Set("src", c.Source)
}

func (w *Window) PresentVideo(c backend.Video) backend.VideoState {
	v := &w.video
	if v.owner != c.ID {
		v.close()
		w.attachVideo(c)
	}
	v.visible = true
	rect := w.canvas.Call("getBoundingClientRect")
	dpr := js.Global().Get("devicePixelRatio").Float()
	px := func(n int) float64 { return float64(n) / dpr }
	b, clip := c.Box, c.Clip
	retry := v.retry.Get("style")
	retry.Set("left", fmt.Sprintf("%.3fpx", rect.Get("left").Float()+px(clip.Min.X+clip.Max.X)/2))
	retry.Set("top", fmt.Sprintf("%.3fpx", rect.Get("top").Float()+px(clip.Min.Y+clip.Max.Y)/2))
	style := v.host.Get("style")
	style.Set("left", fmt.Sprintf("%.3fpx", rect.Get("left").Float()+px(b.Min.X)))
	style.Set("top", fmt.Sprintf("%.3fpx", rect.Get("top").Float()+px(b.Min.Y)))
	style.Set("width", fmt.Sprintf("%.3fpx", px(b.Dx())))
	style.Set("height", fmt.Sprintf("%.3fpx", px(b.Dy())))
	style.Set("clipPath", fmt.Sprintf("inset(%.3fpx %.3fpx %.3fpx %.3fpx)",
		px(clip.Min.Y-b.Min.Y), px(b.Max.X-clip.Max.X), px(b.Max.Y-clip.Max.Y), px(clip.Min.X-b.Min.X)))

	m := v.media
	if m.Get("volume").Float() != float64(c.Volume) {
		m.Set("volume", c.Volume)
	}
	if m.Get("playbackRate").Float() != float64(c.Speed) {
		m.Set("playbackRate", c.Speed)
	}
	s := backend.VideoState{EventDriven: true}
	if err := m.Get("error"); err.Truthy() {
		v.caption.Set("hidden", true)
		s.Err = fmt.Errorf("video: browser playback error %d", err.Get("code").Int())
		v.retry.Set("hidden", true)
		return s
	}
	s.Ready = m.Get("readyState").Int() >= 1
	if s.Ready {
		s.Audio = v.audioSelection(c.AudioID)
	}
	if s.Ready && v.serial != c.Serial {
		v.serial = c.Serial
		m.Set("currentTime", c.Seek.Seconds())
	}
	if v.interrupted {
		v.interrupted, v.playing, s.Interrupted = false, false, true
	} else if v.playing != c.Play {
		v.playing = c.Play
		if c.Play {
			v.start()
		} else {
			v.retry.Set("hidden", true)
			m.Call("pause")
		}
	}
	s.Ended = m.Get("ended").Bool()
	s.Playing = !m.Get("paused").Bool() && !s.Ended
	s.Buffering = s.Playing && m.Get("readyState").Int() < 3
	s.Seeking = m.Get("seeking").Bool()
	s.Position = time.Duration(m.Get("currentTime").Float() * float64(time.Second))
	if d := m.Get("duration").Float(); d > 0 && !math.IsInf(d, 1) {
		s.Duration = time.Duration(d * float64(time.Second))
	}
	if s.Ended {
		v.playing = false
	}
	text, next := c.Subtitles.At(s.Position)
	s.NextSubtitle = next
	hide := text == "" || !s.Ready || s.Ended
	v.caption.Set("hidden", hide)
	if !hide {
		if v.caption.Get("textContent").String() != text {
			v.caption.Set("textContent", text)
		}
		h := px(b.Dy())
		if width := m.Get("videoWidth").Float(); width > 0 {
			h = min(h, px(b.Dx())*m.Get("videoHeight").Float()/width)
		}
		style := v.caption.Get("style")
		style.Set("fontSize", fmt.Sprintf("%.2fpx", max(14, h*.052)))
		style.Set("bottom", fmt.Sprintf("%.2fpx", (px(b.Dy())-h)/2+h*.06))
	}
	return s
}
