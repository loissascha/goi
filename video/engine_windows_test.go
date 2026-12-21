//go:build amd64 && !sdl3 && !gogpu

package video

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/backend/win32"
)

func TestWin32VideoLayer(t *testing.T) {
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires an interactive desktop")
	}
	data, err := os.ReadFile("../examples/video/check.mp4")
	if err != nil {
		t.Fatal(err)
	}
	p, err := OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	p.SetVolume(0)
	p.Play()
	start := time.Now()
	stage := 0
	err = goi.Run(goi.Options{Title: "Goi video layer", Width: 540, Height: 340, Scale: 1.25, OnDemand: true}, func(u *goi.UI) {
		if time.Since(start) > 10*time.Second {
			t.Errorf("timeout in stage %d: %+v", stage, p.State())
			u.Close()
			return
		}
		u.RequestRedrawAfter(40 * time.Millisecond)
		if stage == 2 { // remove the view for one frame
			stage++
			return
		}
		if stage == 3 {
			if s := p.State(); s.Ready || s.Playing {
				t.Error("did not detach", s)
			}
			stage++
		}
		height := float32(190)
		if stage == 1 {
			height = 440 // clip without scaling to the visible height
		}
		OverlayHeight(u, p, height, func(o *goi.UI) { o.Button("overlay", "Overlay") })
		s := p.State()
		if s.Err != nil {
			t.Error(s.Err)
			u.Close()
			return
		}
		switch stage {
		case 0:
			if s.Playing && s.Position > 350*time.Millisecond {
				stage++
			}
		case 1:
			if s.Position > 700*time.Millisecond {
				stage++
			}
		case 4:
			if s.Ready && !s.Playing && s.Position >= 600*time.Millisecond {
				stage++
				u.Close()
			}
		}
	})
	if err != nil || stage != 5 {
		t.Fatalf("stage %d: %v", stage, err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p.source); !os.IsNotExist(err) {
		t.Fatal("staged file retained", err)
	}
}

func TestMediaEngine(t *testing.T) {
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires an interactive desktop")
	}
	path, err := filepath.Abs("../examples/video/check.mp4")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("file", func(t *testing.T) { exerciseEngine(t, path) })
	t.Run("HTTPS", func(t *testing.T) {
		if os.Getenv("GOI_TEST_HTTPS") != "1" {
			t.Skip("requires internet access to MDN's CC0 sample")
		}
		w := testWindow(t)
		var e engine
		defer e.close()
		if err := e.open(w.Handle(), "https://interactive-examples.mdn.mozilla.net/media/cc0-videos/flower.mp4"); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			s := e.update(backend.Video{Speed: 1, Play: true, Seek: time.Second, Serial: 1})
			if s.Err != nil {
				t.Fatal(s.Err)
			}
			if s.Playing && s.Position > 1500*time.Millisecond {
				t.Log(s.Position, s.Duration)
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("HTTPS playback timed out")
	})
	t.Run("unauthorized", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer server.Close()
		w := testWindow(t)
		var e engine
		defer e.close()
		if err := e.open(w.Handle(), server.URL+"/video.mp4?token=expired-credential"); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			s := e.update(backend.Video{Speed: 1})
			if s.Err != nil {
				if strings.Contains(s.Err.Error(), "expired-credential") || strings.Contains(s.Err.Error(), server.URL) {
					t.Fatal("source leaked into error")
				}
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("no error for rejected HTTP request")
	})
	t.Run("HTTP", func(t *testing.T) {
		var ranged atomic.Bool
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("token") != "sample+token" || r.URL.Query().Get("id") != "7" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if r.Header.Get("Range") != "" {
				ranged.Store(true)
			}
			http.ServeFile(w, r, path)
		}))
		defer server.Close()
		exerciseEngine(t, server.URL+"/api/movies/stream?id=7&token=sample%2Btoken")
		if !ranged.Load() {
			t.Fatal("no byte range request")
		}
	})
}

func testWindow(t *testing.T) *win32.Window {
	t.Helper()
	w := new(win32.Window)
	w.Open = func(backend.Driver, func(string) bool) {}
	w.Width, w.Height = 640, 360
	w.Scale = 1
	if err := w.Create(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Destroy)
	return w
}

func exerciseEngine(t *testing.T, path string) {
	w := testWindow(t)
	var e engine
	defer e.close()
	if err := e.open(w.Handle(), path); err != nil {
		t.Fatal(err)
	}
	c := backend.Video{Speed: 1}
	wait := func(done func(backend.VideoState) bool) {
		t.Helper()
		stop := time.Now().Add(6 * time.Second)
		for {
			s := e.update(c)
			if s.Err != nil || s.Audio.Err != nil || time.Now().After(stop) {
				t.Fatalf("%+v", s)
			}
			if done(s) {
				t.Logf("%+v", s)
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	wait(func(s backend.VideoState) bool { return s.Ready && s.Duration > 29*time.Second })
	wait(func(s backend.VideoState) bool { return len(s.Audio.Options) == 2 })
	if e.media.number(36) != 0 {
		t.Fatal("volume was not muted")
	}
	c.Volume = .25
	wait(func(s backend.VideoState) bool { return !s.Playing && e.media.number(36) == .25 })
	c.Volume = 0
	wait(func(s backend.VideoState) bool { return !s.Playing && e.media.number(36) == 0 })
	c.AudioID = 1
	wait(func(s backend.VideoState) bool { return s.Audio.Selected == 1 })
	if filepath.IsAbs(path) {
		checkBeeps(t, &e, path, 1)
	}
	c.AudioID = 2
	wait(func(s backend.VideoState) bool { return s.Audio.Selected == 2 })
	if filepath.IsAbs(path) {
		checkBeeps(t, &e, path, 2)
	}
	c.Seek, c.Serial, c.Play, c.Speed = 12*time.Second, 1, true, 1.5
	wait(func(s backend.VideoState) bool { return s.Playing && s.Position > 12500*time.Millisecond })
	if e.media.number(23) != 1.5 {
		t.Fatal("rate was reset")
	}
	c.AudioID = 1
	wait(func(s backend.VideoState) bool { return s.Audio.Selected == 1 && s.Position > 13*time.Second })
	c.Play = false
	wait(func(s backend.VideoState) bool { return !s.Playing })
	c.Seek, c.Serial = 5*time.Second, 2
	wait(func(s backend.VideoState) bool {
		return !s.Seeking && s.Position >= 4900*time.Millisecond && s.Position < 6*time.Second
	})
	c.Seek, c.Serial, c.Play = 29*time.Second, 3, true
	wait(func(s backend.VideoState) bool { return s.Ended })
	c.Seek, c.Serial = 0, 4
	wait(func(s backend.VideoState) bool {
		return s.Playing && s.Position > 300*time.Millisecond && s.Position < 3*time.Second
	})
}
