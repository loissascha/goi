// Package video provides playback on Linux, Android, macOS (Cocoa), Windows amd64 (Win32) and Web.
// Only one view can be visible at a time in each window.
package video

import (
	"errors"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/playback"
)

var ErrUnsupported = errors.New("video: no playback backend on this platform")

// State is the most recent report from the decoder. Duration may be unknown.
type State struct {
	AudioTrackID                     int // zero when the decoder reports no selection
	AudioTrackErr                    error
	Volume, Speed                    float32 // requested gain (0–1) and playback rate (0.5–2)
	SubtitleID                       string
	SubtitleLoading                  bool
	SubtitleErr                      error
	Position, Duration               time.Duration
	Ready, Playing, Buffering, Ended bool
	Err                              error
}

// Player starts paused. Keep it across frames and Close it when finished.
type Player struct {
	background    bool
	audio         backend.AudioSelection
	audioID       int
	volume, speed float32
	mu            sync.Mutex
	id            int32
	source        string
	cleanup       func() error
	state         State
	play          bool
	seek          time.Duration
	serial        int32
	wake          goi.Waker
	tracks        []*subtitleTrack
	selected      *subtitleTrack
	stopSubtitle  func()
	subtitleErr   error
	frameReader   chan struct{}
	notify        chan struct{} // asynchronous decoder, including while minimized
}

var nextID atomic.Int32

func newPlayer(source string, cleanup func() error) *Player {
	return &Player{id: nextID.Add(1), source: source, cleanup: cleanup, volume: 1, speed: 1}
}

// Open accepts a native file path or an HTTP(S) URL. Preparation is asynchronous
// and begins when the player is displayed. Inspect State for decoder errors.
func Open(source string) (*Player, error) {
	if !supported {
		return nil, ErrUnsupported
	}
	path, err := resolve(source)
	if err != nil {
		return nil, err
	}
	return newPlayer(path, nil), nil
}

func resolve(source string) (string, error) {
	if strings.Contains(source, "://") {
		u, err := url.Parse(source)
		if err != nil || u.Hostname() == "" || u.Scheme != "https" && u.Scheme != "http" {
			return "", errors.New("video: invalid HTTP(S) URL")
		}
		return source, nil
	}
	if runtime.GOOS == "js" {
		return "", errors.New("video: use an HTTP(S) URL or OpenReader in a browser")
	}
	path, err := filepath.Abs(source)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("video: expected a regular file")
	}
	return path, nil
}

// OpenReader copies a finite clip (e.g. from embed.FS) to a seekable
// temporary file or browser Blob before returning. Use Open for network streams.
func OpenReader(r io.Reader) (*Player, error) {
	if !supported {
		return nil, ErrUnsupported
	}
	return stage(r)
}

func (p *Player) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.state
	s.AudioTrackID, s.AudioTrackErr = p.audio.Selected, p.audio.Err
	s.Volume, s.Speed = p.volume, p.speed
	if p.selected != nil {
		s.SubtitleID, s.SubtitleLoading, s.SubtitleErr = p.selected.info.ID, p.stopSubtitle != nil, p.subtitleErr
	}
	return s
}

func (p *Player) Play()  { p.setPlaying(true) }
func (p *Player) Pause() { p.setPlaying(false) }

// BackgroundPlaybackSupported reports support for minimized Linux or Win32 playback
// or an Android build with goi-android -background-playback.
func BackgroundPlaybackSupported() bool {
	return supported && (runtime.GOOS == "windows" || runtime.GOOS == "linux") || playback.BackgroundEnabled()
}

// SetBackgroundPlayback keeps an already playing soundtrack running when
// Android hides the Activity or the Linux or Win32 window is minimized.
func (p *Player) SetBackgroundPlayback(enabled bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id == 0 {
		return os.ErrClosed
	}
	if enabled && !BackgroundPlaybackSupported() {
		return ErrUnsupported
	}
	p.background = enabled
	p.changed()
	return nil
}

// SetVolume changes this player's gain, clamped to 0 (silent) through 1.
func (p *Player) SetVolume(volume float32) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id != 0 && !math.IsNaN(float64(volume)) {
		p.volume = min(1, max(0, volume))
		p.changed()
	}
}

// SetSpeed changes playback rate without starting a paused player.
// The requested rate is clamped to 0.5–2 times normal speed.
func (p *Player) SetSpeed(speed float32) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id != 0 && !math.IsNaN(float64(speed)) {
		p.speed = min(2, max(.5, speed))
		p.changed()
	}
}

func (p *Player) setPlaying(play bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id == 0 {
		return
	}
	p.setPlayingLocked(play)
	p.changed()
}

func (p *Player) changed() {
	select {
	case p.notify <- struct{}{}:
	default:
	}
	p.wake.RequestRedraw()
}

func (p *Player) setPlayingLocked(play bool) {
	if play && p.state.Ended {
		p.seekTo(0)
	}
	p.play = play
}

// Seek requests the nearest playable position. It is not frame accurate.
func (p *Player) Seek(at time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id == 0 {
		return
	}
	p.seekTo(at)
	p.changed()
}

func (p *Player) seekTo(at time.Duration) {
	if p.state.Duration > 0 {
		at = min(at, p.state.Duration)
	}
	p.seek = max(0, min(at, (1<<31-1)*time.Millisecond))
	p.serial++
	p.state.Ended = false
	p.state.Position = p.seek
}

// Close removes any staged clip and requests detachment on the next draw.
func (p *Player) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id == 0 {
		return nil
	}
	p.id = 0
	p.cancelSubtitle()
	p.tracks, p.selected = nil, nil
	p.audio = backend.AudioSelection{}
	p.state = State{Err: os.ErrClosed}
	p.changed()
	if p.cleanup != nil {
		return p.cleanup()
	}
	return nil
}

// View reserves a row and fits the video inside it, preserving aspect ratio.
// Removing it pauses playback.
func View(u *goi.UI, p *Player, height float32) {
	u.Canvas(height, func(r *goi.Renderer, b goi.Rect) error {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.id != 0 {
			p.wake = u.Waker()
			p.present(u, r, b)
		}
		return nil
	})
}

// Overlay fills the remaining region with the video and lays out ordinary
// Goi widgets over it. Use OverlayHeight for an inline player.
func Overlay(u *goi.UI, p *Player, layout func(*goi.UI)) {
	OverlayHeight(u, p, u.AvailableHeight(), layout)
}

// OverlayHeight is like Overlay but reserves a fixed height.
func OverlayHeight(u *goi.UI, p *Player, height float32, layout func(*goi.UI)) {
	u.Stack(height, func(layer *goi.UI) { View(layer, p, height) }, layout)
}
