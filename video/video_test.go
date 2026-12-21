package video

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/loissascha/goi/internal/backend"
)

func TestAudioTrackSelection(t *testing.T) {
	p := newPlayer("test", nil)
	if p.SelectAudioTrack(1) == nil {
		t.Fatal("accepted a track before discovery")
	}
	p.audio = backend.AudioSelection{Selected: 1, Options: []backend.AudioOption{
		{Language: "en"}, {Language: "en", Label: "Commentary"}, {Language: "und"},
	}}
	tracks := p.AudioTracks()
	if tracks[0].Label != "en" || tracks[1].Label != "Commentary" || tracks[2].Label != "Track 3" {
		t.Fatal(tracks)
	}
	if err := p.SelectAudioTrack(tracks[1].ID); err != nil {
		t.Fatal(err)
	}
	if p.SelectAudioTrack(4) == nil || p.audioID != 2 || p.State().AudioTrackID != 1 {
		t.Fatal("invalid request replaced pending selection or changed confirmed track")
	}
	p.Close()
	if len(p.AudioTracks()) != 0 || !errors.Is(p.SelectAudioTrack(1), os.ErrClosed) {
		t.Fatal("closed player retained audio options")
	}
}

func TestTransportBetweenDecoderReports(t *testing.T) {
	p := newPlayer("test", nil)
	p.state = State{Ready: true, Position: 15 * time.Second, Duration: 30 * time.Second}
	p.transport(mediaToggle, 0)
	p.transport(mediaToggle, 0)
	if p.play {
		t.Fatal("two toggles should cancel before a draw")
	}
	p.transport(mediaSkip, 10000)
	p.transport(mediaSkip, 10000)
	if p.seek != 30*time.Second || p.play {
		t.Fatal("paused skips must accumulate and clamp", p.seek)
	}
	p.transport(mediaSeek, 3500)
	p.transport(mediaPlay, 0)
	p.transport(mediaSkip, -10000)
	if !p.play || p.seek != 0 {
		t.Fatal("rewind should preserve playback and clamp at zero")
	}
	p.transport(mediaPause, 0)
	p.state.Ended = true
	p.state.Position = p.state.Duration
	p.transport(mediaPlay, 0)
	if !p.play || p.state.Ended || p.state.Position != 0 {
		t.Fatal("expected replay")
	}
	p.Close()
	p.transport(mediaSeek, 5000)
	if p.state.Position != 0 {
		t.Fatal("closed player accepted session command")
	}
}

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
