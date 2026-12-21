package video

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/loissascha/goi/internal/subtitle"
)

// Subtitle describes one UTF-8 WebVTT or SRT track. Supply either Source
// (native file path or absolute HTTP(S) URL) or Data (e.g. go:embed).
type Subtitle struct {
	ID, Label, Language string
	Source              string
	Data                []byte
}

type subtitleTrack struct {
	info  Subtitle
	track *subtitle.Track
}

const maxSubtitleBytes = 8 << 20

// AddSubtitle registers a unique nonempty ID. Embedded text is parsed now;
// external sources load on first selection. Tracks start disabled.
func (p *Player) AddSubtitle(s Subtitle) error {
	if strings.TrimSpace(s.ID) == "" || (s.Source == "") == (s.Data == nil) {
		return errors.New("video: provide a subtitle ID and exactly one of Source or Data")
	}
	if s.Label == "" {
		s.Label = s.Language
	}
	if s.Label == "" {
		s.Label = s.ID
	}
	t := &subtitleTrack{info: s}
	if s.Data != nil {
		if len(s.Data) > maxSubtitleBytes {
			return errors.New("subtitles: larger than 8 MiB")
		}
		var err error
		t.track, err = subtitle.Parse(s.Data)
		if err != nil {
			return err
		}
		t.info.Data = nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id == 0 {
		return os.ErrClosed
	}
	for _, existing := range p.tracks {
		if existing.info.ID == s.ID {
			return errors.New("video: duplicate subtitle ID")
		}
	}
	p.tracks = append(p.tracks, t)
	p.wake.RequestRedraw()
	return nil
}

// Subtitles returns track metadata in registration order without URLs or data.
func (p *Player) Subtitles() []Subtitle {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Subtitle, len(p.tracks))
	for i, t := range p.tracks {
		out[i] = t.info
		out[i].Source = ""
	}
	return out
}

// SelectSubtitle switches tracks, or disables subtitles for an empty ID.
// Check State.SubtitleErr for asynchronous failures. Select again to retry.
func (p *Player) SelectSubtitle(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id == 0 {
		return os.ErrClosed
	}
	var selected *subtitleTrack
	if id != "" {
		for _, t := range p.tracks {
			if t.info.ID == id {
				selected = t
				break
			}
		}
		if selected == nil {
			return errors.New("video: unknown subtitle ID")
		}
	}
	p.cancelSubtitle()
	p.selected, p.subtitleErr = selected, nil
	p.wake.RequestRedraw()
	if selected == nil || selected.track != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.stopSubtitle = cancel
	go func() {
		defer cancel()
		timeout, stop := context.WithTimeout(ctx, 20*time.Second)
		defer stop()
		track, err := loadSubtitle(timeout, selected.info.Source)
		p.mu.Lock()
		defer p.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		if timeout.Err() != nil {
			track, err = nil, timeout.Err()
		}
		selected.track, p.subtitleErr, p.stopSubtitle = track, err, nil
		p.wake.RequestRedraw()
	}()
	return nil
}

func (p *Player) cancelSubtitle() {
	if p.stopSubtitle != nil {
		p.stopSubtitle()
		p.stopSubtitle = nil
	}
}

func (p *Player) activeTrack() *subtitle.Track {
	if p.selected == nil {
		return nil
	}
	return p.selected.track
}

func loadSubtitle(ctx context.Context, source string) (*subtitle.Track, error) {
	path, err := resolve(source)
	if err != nil {
		return nil, err
	}
	var reader io.ReadCloser
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
		if err != nil {
			return nil, errors.New("subtitles: invalid URL")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, errors.New("subtitles: download failed")
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("subtitles: HTTP %d", resp.StatusCode)
		}
		reader = resp.Body
	} else {
		reader, err = os.Open(path)
		if err != nil {
			return nil, err
		}
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, maxSubtitleBytes+1))
	if err != nil {
		return nil, errors.New("subtitles: read failed")
	}
	if len(data) > maxSubtitleBytes {
		return nil, errors.New("subtitles: larger than 8 MiB")
	}
	return subtitle.Parse(data)
}
