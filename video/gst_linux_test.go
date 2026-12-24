//go:build !android && !sdl3

package video

import (
	"bytes"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/backend"
)

func TestLinuxMediaKeys(t *testing.T) {
	p := newPlayer("test", nil)
	l := linuxLayer{p: p}
	l.MediaKey(0x1008ff14, false)
	l.MediaKey(0x1008ff14, true)
	l.MediaKey(0x1008ff97, false)
	l.MediaKey(0x1008ff97, true)
	l.MediaKey(0x1008ff3e, false)
	if !p.play || p.seek != 10*time.Second {
		t.Fatal(p.play, p.seek)
	}
	l.MediaKey(0x1008ff31, false)
	if p.play || p.seek != 10*time.Second {
		t.Fatal(p.play, p.seek)
	}
	l.MediaKey(0x1008ff15, false)
	if p.play || p.seek != 0 {
		t.Fatal(p.play, p.seek)
	}
}

func TestLinuxVideoHTTP(t *testing.T) {
	if os.Getenv("GOI_TEST_VIDEO") != "1" {
		t.Skip("requires GStreamer HTTP and MP4 plugins")
	}
	data, err := os.ReadFile("../examples/video/check.mp4")
	if err != nil {
		t.Fatal(err)
	}
	var ranged atomic.Bool
	var truncated atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "token=test%2Bsecret" {
			http.Error(w, "denied", 401)
			return
		}
		if truncated.Load() {
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			w.Write(data[:512])
			return
		}
		if h := r.Header.Get("Range"); h != "" && h != "bytes=0-" {
			ranged.Store(true)
		}
		http.ServeContent(w, r, "movie.mp4", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	for _, mode := range []string{"expired", "truncated", "healthy"} {
		truncated.Store(mode == "truncated")
		ranged.Store(false)
		src := server.URL + "/movie?token=test%2Bsecret"
		if mode == "expired" {
			src += "expired"
		}
		var d decoder
		err := d.open(src, true)
		c := backend.Video{Serial: 1, Seek: 25 * time.Second, Speed: 1}
		for until := time.Now().Add(8 * time.Second); err == nil && time.Now().Before(until); {
			err = d.update(c)
			if d.state.Ready && !d.state.Buffering && d.state.Position >= c.Seek {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		d.close()
		if mode == "healthy" && (err != nil || !ranged.Load() || d.state.Position < c.Seek || d.state.Buffering) {
			t.Fatalf("range=%t state=%+v err=%v", ranged.Load(), d.state, err)
		}
		if mode != "healthy" && (err == nil || strings.Contains(err.Error(), "secret")) {
			t.Fatal(mode, "missing or unsafe error")
		}
	}
}

type fakeScreenSaver struct {
	calls chan uint32
	grant chan struct{}
}

func (s fakeScreenSaver) Inhibit(app, reason string) (uint32, *dbus.Error) {
	s.calls <- 0
	<-s.grant
	return 42, nil
}

func (s fakeScreenSaver) UnInhibit(cookie uint32) *dbus.Error {
	s.calls <- cookie
	return nil
}

func TestLinuxSessionIdle(t *testing.T) {
	if os.Getenv("GOI_TEST_MPRIS") != "1" {
		t.Skip("use dbus-run-session")
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	const name = "org.freedesktop.ScreenSaver"
	fake := fakeScreenSaver{make(chan uint32, 4), make(chan struct{})}
	if err := conn.Export(fake, "/org/freedesktop/ScreenSaver", name); err != nil {
		t.Fatal(err)
	}
	if reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal(reply, err)
	}
	p := newPlayer("test", nil)
	s := openSession(p, p.id, true)
	if s == nil {
		t.Fatal("missing session")
	}
	defer s.conn.Close()
	expect := func(want uint32) {
		t.Helper()
		select {
		case got := <-fake.calls:
			if got != want {
				t.Fatalf("cookie %d, want %d", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("missing screen saver call")
		}
	}
	s.inhibitIdle(true)
	expect(0)
	s.inhibitIdle(true)
	s.inhibitIdle(false) // pause before the desktop grants the request
	close(fake.grant)
	expect(42)
	s.inhibitIdle(true)
	expect(0)
	s.inhibitIdle(false)
	expect(42)
}

func BenchmarkVideoIdle(b *testing.B) {
	s := &mediaSession{inhibited: true}
	for b.Loop() {
		s.inhibitIdle(true)
	}
}

func TestLinuxSession(t *testing.T) {
	if os.Getenv("GOI_TEST_MPRIS") != "1" {
		t.Skip("use dbus-run-session")
	}
	p := newPlayer("test-secret", nil)
	p.state = State{Ready: true, Duration: 30 * time.Second}
	s := openSession(p, p.id, true)
	if s == nil {
		t.Fatal("missing session")
	}
	defer s.conn.Close()
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	obj := conn.Object(s.conn.Names()[0], mediaPath)
	call := func(name string, args ...any) {
		t.Helper()
		if err := obj.Call(mediaPlayer+"."+name, 0, args...).Err; err != nil {
			t.Fatal(err)
		}
		s.publish()
	}
	call("Play")
	call("Seek", int64(3e6))
	call("SetPosition", s.track, int64(9e6))
	v, err := obj.GetProperty(mediaPlayer + ".Position")
	if err != nil || v.Value() != int64(9e6) {
		t.Fatal(v, err)
	}
	v, err = obj.GetProperty(mediaPlayer + ".PlaybackStatus")
	if err != nil || v.Value() != "Playing" {
		t.Fatal(v, err)
	}
	v, err = obj.GetProperty(mediaPlayer + ".Metadata")
	if err != nil || strings.Contains(v.String(), "secret") {
		t.Fatal(v, err)
	}
	call("Pause")
	call("Stop")
	if p.State().Position != 0 {
		t.Fatal(p.State())
	}
}

func TestLinuxNonSeekableCommands(t *testing.T) {
	p := newPlayer("live", nil)
	p.state = State{Ready: true, Duration: 30 * time.Second, Position: 12 * time.Second}
	s := &mediaSession{p: p, track: "/test"}
	if s.properties(mediaPlayer)["CanSeek"].Value() != false {
		t.Fatal("advertised seeking based on duration")
	}
	m := mediaCommands{s}
	m.Play()
	m.Skip(2000000)
	m.SetPosition(s.track, 3000000)
	m.Stop()
	if p.play || p.serial != 0 || p.State().Position != 12*time.Second {
		t.Fatal("non-seekable transport moved the clock")
	}
}

func TestLinuxVideoWindow(t *testing.T) {
	if os.Getenv("GOI_TEST_VIDEO_WINDOW") != "1" {
		t.Skip("requires a desktop and GStreamer; muted")
	}
	data, err := os.ReadFile("../examples/video/check.mp4")
	if err != nil {
		t.Fatal(err)
	}
	for _, renderer := range []string{"software", "gles"} {
		fullscreen := os.Getenv("GOI_TEST_VIDEO_FULLSCREEN") == "1"
		p, err := OpenReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		p.SetVolume(0)
		sub, err := os.ReadFile("../examples/video/german.srt")
		if err != nil {
			t.Fatal(err)
		}
		if err := p.AddSubtitle(Subtitle{ID: "de", Data: sub}); err != nil {
			t.Fatal(err)
		}
		if err := p.SelectSubtitle("de"); err != nil {
			t.Fatal(err)
		}
		stage := 0
		start := time.Now()
		err = goi.Run(goi.Options{Title: "Goi muted video check", Renderer: renderer, Width: 600, Height: 400, Scale: 1.25, OnDemand: true}, func(u *goi.UI) {
			s := p.State()
			if s.Err != nil || time.Since(start) > 10*time.Second {
				t.Errorf("stage %d: %+v", stage, s)
				u.Close()
				return
			}
			if stage == 3 && (!fullscreen || !u.Window().State().Fullscreen) {
				// Remove the view for a frame; reattach at the paused position.
				stage++
				u.RequestRedraw()
				return
			}
			if stage == 4 && s.Ready && !s.Buffering && !s.Playing && s.Position >= 5500*time.Millisecond {
				stage++
				u.Close()
				return
			}
			height := float32(190)
			if stage > 0 {
				height = 270
			}
			OverlayHeight(u, p, height, func(o *goi.UI) { o.Button("overlay", "On picture") })
			switch stage {
			case 0:
				if s.Ready {
					if err := p.SelectAudioTrack(2); err != nil {
						t.Error(err)
					}
					p.Seek(5 * time.Second)
					stage++
				}
			case 1:
				if s.AudioTrackID == 2 && !s.Buffering && s.Position >= 5*time.Second {
					if fullscreen {
						u.Window().SetFullscreen(true)
					}
					p.Play()
					stage++
				}
			case 2:
				if s.Playing && s.Position > 5500*time.Millisecond && (!fullscreen || u.Window().State().Fullscreen) {
					p.Pause()
					if fullscreen {
						u.Window().SetFullscreen(false)
					}
					stage++
				}
			}
		})
		if err != nil || stage != 5 || p.State().Ready {
			t.Fatalf("%s stage %d: %v %+v", renderer, stage, err, p.State())
		}
		t.Log(renderer, time.Since(start))
	}
}

func TestLinuxVideoSuspension(t *testing.T) {
	if os.Getenv("GOI_TEST_VIDEO") != "1" {
		t.Skip("requires GStreamer with H.264 and AAC")
	}
	p, err := Open("../examples/video/check.mp4")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	l := &linuxLayer{p: p, notify: make(chan struct{}, 1), done: make(chan struct{}), silent: true}
	p.notify = l.notify
	go l.run()
	defer l.Close()
	wait := func(check func(State) bool) State {
		t.Helper()
		for until := time.Now().Add(4 * time.Second); time.Now().Before(until); {
			s := p.State()
			if s.Err != nil {
				t.Fatal(s.Err)
			}
			if check(s) {
				return s
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timeout %+v", p.State())
		return State{}
	}
	p.Play()
	wait(func(s State) bool { return s.Playing && s.Position > 200*time.Millisecond })
	l.Suspend(true)
	paused := wait(func(s State) bool { return !s.Ready && !s.Playing })
	l.Suspend(false)
	wait(func(s State) bool {
		return s.Ready && !s.Buffering && !s.Playing && s.Position >= paused.Position-time.Millisecond
	})
	if err := p.SetBackgroundPlayback(true); err != nil {
		t.Fatal(err)
	}
	p.Play()
	l.Suspend(true)
	wait(func(s State) bool { return s.Playing && s.Position > paused.Position+200*time.Millisecond })
	p.Pause()
	wait(func(s State) bool { return !s.Playing })
	p.Seek(4 * time.Second)
	p.Play()
	wait(func(s State) bool { return s.Playing && s.Position > 4100*time.Millisecond })
	l.Suspend(false)
	p.Close()
	select {
	case <-l.done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker survived Close")
	}
}

func TestLinuxDecoder(t *testing.T) {
	if os.Getenv("GOI_TEST_VIDEO") != "1" {
		t.Skip("requires GStreamer with H.264 and AAC")
	}
	source, err := filepath.Abs("../examples/video/check.mp4")
	if err != nil {
		t.Fatal(err)
	}
	var d decoder
	defer d.close()
	if err := d.open(source, true); err != nil {
		t.Fatal(err)
	}
	c := backend.Video{Speed: 1}
	wait := func(check func(backend.VideoState, *image.RGBA) bool) {
		t.Helper()
		for until := time.Now().Add(6 * time.Second); time.Now().Before(until); {
			if err := d.update(c); err != nil {
				t.Fatal(err)
			}
			pic, err := d.picture(nil)
			if err != nil {
				t.Fatal(err)
			}
			if check(d.state, pic) {
				t.Log(d.state)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timeout: %+v", d.state)
	}
	wait(func(s backend.VideoState, pic *image.RGBA) bool {
		return s.Ready && !s.Playing && s.Duration >= 29*time.Second && pic != nil && pic.Rect.Size() == image.Pt(640, 360)
	})
	if len(d.state.Audio.Options) != 2 {
		t.Fatal(d.state.Audio)
	}
	c.AudioID, c.Speed, c.Serial, c.Seek = 2, 1.5, 1, 5*time.Second
	wait(func(s backend.VideoState, pic *image.RGBA) bool {
		return s.Audio.Selected == 2 && !s.Seeking && s.Position >= c.Seek && pic != nil
	})
	c.Play = true
	wait(func(s backend.VideoState, pic *image.RGBA) bool {
		return s.Playing && s.Position > c.Seek+300*time.Millisecond && pic != nil
	})
	c.AudioID = 1
	wait(func(s backend.VideoState, pic *image.RGBA) bool { return s.Audio.Selected == 1 && s.Playing })
	c.Serial, c.Seek = 2, 29900*time.Millisecond
	wait(func(s backend.VideoState, pic *image.RGBA) bool { return s.Ended })
	c.Serial, c.Seek = 3, 0
	wait(func(s backend.VideoState, pic *image.RGBA) bool {
		return s.Playing && s.Position < time.Second && pic != nil
	})
}
