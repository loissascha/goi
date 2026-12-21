package video

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSource(t *testing.T) {
	const stream = "https://example.org/api/movies/stream?id=7&token=sample%2Btoken"
	if got, err := resolve(stream); err != nil || got != stream {
		t.Fatal("stream URL changed")
	}
	for _, src := range []string{"rtsp://host/video", "https://%zz?token=secret", "http:///stream?token=secret", t.TempDir()} {
		if _, err := resolve(src); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("expected a safe source error")
		}
	}
}

func TestStagedClipLifetime(t *testing.T) {
	const clip = "\x00\x00\x00\x18ftypisomdata"
	p, err := stage(strings.NewReader(clip))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if runtime.GOOS == "js" {
		if !strings.HasPrefix(p.source, "blob:") {
			t.Fatal("expected browser object URL")
		}
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
		return
	}
	path, err := resolve(p.source)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(path, ".mp4") {
		t.Fatal("missing MP4 extension for AVFoundation")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != clip {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("clip not removed")
	}
	p.Play()
	p.Seek(time.Second)
	if !errors.Is(p.State().Err, os.ErrClosed) || p.play {
		t.Fatal("closed player restarted")
	}
}

func TestSeekAndReplay(t *testing.T) {
	p := &Player{id: 1, state: State{Duration: 30 * time.Second}}
	p.Seek(time.Minute)
	if p.State().Position != 30*time.Second {
		t.Fatal(p.State())
	}
	p.state.Ended = true
	p.Play()
	if !p.play || p.State().Position != 0 || p.State().Ended {
		t.Fatal(p.State())
	}
	p.Pause()
	p.Seek(-time.Second)
	if p.play || p.State().Position != 0 {
		t.Fatal(p.State())
	}
}
