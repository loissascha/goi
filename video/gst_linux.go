//go:build !android && !sdl3 && !gogpu

package video

import (
	"errors"
	"fmt"
	"image"
	"net/url"
	"path/filepath"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/loissascha/goi/internal/backend"
	"golang.org/x/sys/unix"
)

// Keep GStreamer optional even in binaries which import video. GStreamer
// owns the clock, decoding threads, resampling, audio sink and HTTP seeking.
// Only the decoder worker touches this pipeline.
type gstAPI struct {
	initCheck                                        func(uintptr, uintptr, uintptr) int32
	makeElement                                      func(string, uintptr) uintptr
	refSink                                          func(uintptr) uintptr
	unref, sampleUnref, messageUnref, tagUnref, free func(uintptr)
	elementType                                      func() uintptr
	valueInit                                        func(*gValue, uintptr) uintptr
	valueUnset                                       func(*gValue)
	valueObject                                      func(*gValue, uintptr)
	valueInt                                         func(*gValue) int32
	setProperty, getProperty                         func(uintptr, string, *gValue)
	set                                              func(uintptr, string, string)
	tags                                             func(uintptr, string, int32, *uintptr)
	tagString                                        func(uintptr, string, **byte) int32
	getBus                                           func(uintptr) uintptr
	pop                                              func(uintptr, uint32) *gstMessage
	buffering                                        func(*gstMessage, *int32)
	state                                            func(uintptr, int32) int32
	getState                                         func(uintptr, *int32, *int32, uint64) int32
	seekingQuery                                     func(int32) uintptr
	query                                            func(uintptr, uintptr) int32
	parseSeeking                                     func(uintptr, uintptr, *int32, uintptr, uintptr)
	queryUnref                                       func(uintptr)
	position, duration                               func(uintptr, int32, *time.Duration) int32
	seek                                             func(uintptr, float64, int32, int32, int32, int64, int32, int64) int32
	pull, preroll                                    func(uintptr, uint64) uintptr
	caps, buffer                                     func(uintptr) uintptr
	structure                                        func(uintptr, uint32) uintptr
	getInt                                           func(uintptr, string, *int32) int32
	extract                                          func(uintptr, uintptr, *byte, uintptr) uintptr
}

// Public GLib GValue and GstMessage prefixes (GstMiniObject followed by type).
type gValue struct {
	typ  uintptr
	data [2]uint64
}
type gstMessage struct {
	typ                 uintptr
	ref, lock, flags    uint32
	copy, dispose, free uintptr
	private             uint32
	data                uintptr
	kind                uint32
}

var gst gstAPI
var loadGst = sync.OnceValue(func() error {
	lib, err := purego.Dlopen("libgstapp-1.0.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return fmt.Errorf("video: GStreamer 1.x and appsink required: %w", err)
	}
	for name, fn := range map[string]any{
		"gst_init_check": &gst.initCheck, "gst_element_factory_make": &gst.makeElement,
		"gst_object_ref_sink": &gst.refSink, "gst_object_unref": &gst.unref,
		"gst_sample_unref": &gst.sampleUnref, "gst_message_unref": &gst.messageUnref,
		"gst_element_get_type": &gst.elementType, "g_value_init": &gst.valueInit,
		"g_value_unset": &gst.valueUnset, "g_value_set_object": &gst.valueObject,
		"g_value_get_int": &gst.valueInt, "g_object_set_property": &gst.setProperty,
		"g_object_get_property": &gst.getProperty, "gst_util_set_object_arg": &gst.set,
		"g_signal_emit_by_name": &gst.tags, "gst_tag_list_get_string": &gst.tagString,
		"gst_tag_list_unref": &gst.tagUnref, "g_free": &gst.free,
		"gst_element_get_bus": &gst.getBus, "gst_bus_pop_filtered": &gst.pop,
		"gst_message_parse_buffering": &gst.buffering, "gst_element_set_state": &gst.state,
		"gst_element_get_state": &gst.getState, "gst_element_query_position": &gst.position,
		"gst_query_new_seeking": &gst.seekingQuery, "gst_element_query": &gst.query,
		"gst_query_parse_seeking": &gst.parseSeeking, "gst_query_unref": &gst.queryUnref,
		"gst_element_query_duration": &gst.duration, "gst_element_seek": &gst.seek,
		"gst_app_sink_try_pull_sample": &gst.pull, "gst_app_sink_try_pull_preroll": &gst.preroll,
		"gst_sample_get_caps": &gst.caps, "gst_sample_get_buffer": &gst.buffer,
		"gst_caps_get_structure": &gst.structure, "gst_structure_get_int": &gst.getInt,
		"gst_buffer_extract": &gst.extract,
	} {
		addr, err := purego.Dlsym(lib, name)
		if err != nil {
			return fmt.Errorf("video: missing GStreamer symbol %s", name)
		}
		purego.RegisterFunc(fn, addr)
	}
	if gst.initCheck(0, 0, 0) == 0 {
		return errors.New("video: GStreamer initialization failed")
	}
	return nil
})

const (
	gstNull    = 1
	gstPaused  = 3
	gstPlaying = 4
	gstTime    = 3
)

type decoder struct {
	bin, sink, bus   uintptr
	state            backend.VideoState
	serial           int32
	speed, volume    float32
	audioID          int
	switching, muted bool
	switchAt         time.Duration
	switchDeadline   time.Time
	buffering        bool
	seekable         bool
	target           int32
	deadline         time.Time
}

func (d *decoder) setSink(name string, sink uintptr) {
	var v gValue
	gst.valueInit(&v, gst.elementType())
	gst.valueObject(&v, sink)
	gst.setProperty(d.bin, name, &v)
	gst.valueUnset(&v)
}

func (d *decoder) open(source string, silent bool) error {
	if err := d.prepare(); err != nil {
		return err
	}
	if silent {
		audio := gst.makeElement("fakesink", 0)
		if audio == 0 {
			return errors.New("video: missing test sink")
		}
		gst.refSink(audio)
		gst.set(audio, "sync", "true")
		d.setSink("audio-sink", audio)
		gst.unref(audio)
	}
	return d.start(source)
}

// Configure both sinks before preroll. The loopback test supplies its own
// private Pulse sink here so it can never fall back to a desktop output.
func (d *decoder) prepare() error {
	if err := loadGst(); err != nil {
		return err
	}
	d.bin = gst.makeElement("playbin", 0)
	d.sink = gst.makeElement("appsink", 0)
	if d.bin == 0 || d.sink == 0 {
		return errors.New("video: install GStreamer playback and app plugins")
	}
	gst.refSink(d.sink)
	d.bus = gst.getBus(d.bin)
	gst.set(d.sink, "caps", "video/x-raw,format=RGBA,pixel-aspect-ratio=1/1")
	gst.set(d.sink, "max-buffers", "2")
	gst.set(d.sink, "drop", "true")
	gst.set(d.sink, "wait-on-eos", "false")
	d.setSink("video-sink", d.sink)
	return nil
}

func (d *decoder) start(source string) error {
	if filepath.IsAbs(source) {
		source = (&url.URL{Scheme: "file", Path: source}).String()
	}
	// No pipeline string interpolation, auto-loaded subtitles or visualizers.
	gst.set(d.bin, "flags", "video+audio+soft-volume+soft-colorbalance+deinterlace+buffering")
	gst.set(d.bin, "uri", source)
	d.target, d.speed, d.volume = gstPaused, 1, 1
	d.deadline = time.Now().Add(20 * time.Second)
	if gst.state(d.bin, gstPaused) == 0 {
		return errors.New("video: could not prepare media")
	}
	return nil
}

func (d *decoder) close() {
	if d.bin != 0 {
		gst.state(d.bin, gstNull)
	}
	for _, obj := range []uintptr{d.bus, d.bin, d.sink} {
		if obj != 0 {
			gst.unref(obj)
		}
	}
}

func (d *decoder) integer(name string) int {
	var v gValue
	gst.getProperty(d.bin, name, &v)
	defer gst.valueUnset(&v)
	return int(gst.valueInt(&v))
}

func trackTag(tags uintptr, key string) string {
	var s *byte
	if gst.tagString(tags, key, &s) == 0 {
		return ""
	}
	defer gst.free(uintptr(unsafe.Pointer(s)))
	return unix.BytePtrToString(s)
}

func (d *decoder) tracks() {
	a := &d.state.Audio
	for i := range min(256, d.integer("n-audio")) {
		var tags uintptr
		gst.tags(d.bin, "get-audio-tags", int32(i), &tags)
		var opt backend.AudioOption
		if tags != 0 {
			opt.Language = trackTag(tags, "language-code")
			opt.Label = trackTag(tags, "title")
			gst.tagUnref(tags)
		}
		a.Options = append(a.Options, opt)
	}
	a.Selected = d.integer("current-audio") + 1
}

func (d *decoder) events() error {
	const eos, failure, buffering = 1, 2, 1 << 5
	for {
		m := gst.pop(d.bus, eos|failure|buffering)
		if m == nil {
			return nil
		}
		kind := m.kind
		if kind == buffering {
			var percent int32
			gst.buffering(m, &percent)
			d.buffering = percent < 100
		}
		gst.messageUnref(uintptr(unsafe.Pointer(m)))
		switch kind {
		case failure:
			// Native debug strings can contain signed URLs.
			return errors.New("video: GStreamer playback failed; check source, codecs and network")
		case eos:
			d.state.Ended = true
		}
	}
}

func (d *decoder) canSeek() bool {
	q := gst.seekingQuery(gstTime)
	defer gst.queryUnref(q)
	var seekable int32
	if gst.query(d.bin, q) != 0 {
		gst.parseSeeking(q, 0, &seekable, 0, 0)
	}
	return seekable != 0
}

func (d *decoder) update(c backend.Video) error {
	if err := d.events(); err != nil {
		return err
	}
	s := &d.state
	if c.Volume != d.volume {
		gst.set(d.bin, "volume", strconv.FormatFloat(float64(c.Volume), 'f', -1, 32))
		d.volume = c.Volume
	}
	var current, pending int32
	if gst.getState(d.bin, &current, &pending, 0) == 0 {
		return errors.New("video: GStreamer state change failed")
	}
	if current >= gstPaused && pending == 0 {
		if !s.Ready {
			if d.integer("n-video") < 1 {
				return errors.New("video: no decodable picture")
			}
			d.tracks()
			d.seekable = d.canSeek()
			s.Ready = true
		}
		s.Seeking = false
		var t time.Duration
		if gst.duration(d.bin, gstTime, &t) != 0 && t > 0 {
			s.Duration = t
		}
		if gst.position(d.bin, gstTime, &t) != 0 && t >= 0 {
			s.Position = t
		}
		// Defer paused changes on non-seekable streams until playback resumes.
		if c.AudioID != 0 && d.audioID != c.AudioID && !d.switching && (c.Play || d.seekable) {
			// playbin switches input-selector pads on the next audio buffer.
			// A paused sink cannot consume it and a flushing seek can block
			// behind the switch. Let it run muted, then restore the still.
			d.switchAt = s.Position
			if !c.Play {
				gst.set(d.bin, "mute", "true")
				d.muted = true
			}
			gst.set(d.bin, "current-audio", strconv.Itoa(c.AudioID-1))
			d.audioID = c.AudioID
			d.switching = true
			d.switchDeadline = time.Now().Add(3 * time.Second)
			s.Audio.Err = nil
		}
		restore := false
		if d.switching {
			s.Audio.Selected = d.integer("current-audio") + 1
			if s.Audio.Selected == d.audioID || time.Now().After(d.switchDeadline) {
				d.switching = false
				if s.Audio.Selected != d.audioID {
					s.Audio.Err = errors.New("video: audio track unavailable")
				}
				// Changing the selector does not discard already queued audio.
				// Flush at the running clock, or restore the original still.
				restore = d.seekable && s.Audio.Err == nil
			}
		}
		if !d.switching && (restore || c.Serial != d.serial || c.Speed != d.speed) {
			at := s.Position
			if restore && !c.Play {
				at = d.switchAt
			}
			if c.Serial != d.serial {
				at = c.Seek
			}
			// GST_SEEK_FLAG_FLUSH | ACCURATE, SET start, unchanged stop.
			if gst.seek(d.bin, float64(c.Speed), gstTime, 3, 1, int64(at), 0, -1) == 0 {
				return errors.New("video: source rejected seek or rate change")
			}
			d.serial, d.speed = c.Serial, c.Speed
			s.Seeking, s.Ended, s.Position = true, false, at
			d.deadline = time.Now().Add(20 * time.Second)
		}
	}
	s.Buffering = !s.Ready || d.buffering || s.Seeking || d.switching
	if !s.Buffering {
		d.deadline = time.Time{}
	} else if d.deadline.IsZero() {
		d.deadline = time.Now().Add(20 * time.Second)
	} else if time.Now().After(d.deadline) {
		return errors.New("video: preparation or buffering timed out")
	}
	target := int32(gstPaused)
	if s.Ready && (c.Play || d.switching) && !s.Ended && !d.buffering {
		target = gstPlaying
	}
	if d.target != target {
		if gst.state(d.bin, target) == 0 {
			return errors.New("video: playback state change failed")
		}
		d.target = target
	}
	if d.muted && !d.switching && c.Play {
		gst.set(d.bin, "mute", "false")
		d.muted = false
	}
	s.Playing = target == gstPlaying && current == gstPlaying && !s.Buffering
	return nil
}

func (d *decoder) picture(dst *image.RGBA) (*image.RGBA, error) {
	var sample uintptr
	if d.target == gstPaused {
		sample = gst.preroll(d.sink, 0)
	} else {
		sample = gst.pull(d.sink, 0)
	}
	if sample == 0 {
		return nil, nil
	}
	defer gst.sampleUnref(sample)
	caps := gst.structure(gst.caps(sample), 0)
	var w, h int32
	gst.getInt(caps, "width", &w)
	gst.getInt(caps, "height", &h)
	if w <= 0 || h <= 0 || int64(w)*int64(h) > 32<<20 {
		return nil, errors.New("video: invalid or oversized picture")
	}
	rect := image.Rect(0, 0, int(w), int(h))
	if dst == nil || dst.Rect != rect {
		dst = image.NewRGBA(rect)
	}
	n := uintptr(len(dst.Pix))
	if gst.extract(gst.buffer(sample), 0, &dst.Pix[0], n) != n {
		return nil, errors.New("video: incomplete picture")
	}
	return dst, nil
}
