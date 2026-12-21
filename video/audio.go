package video

import (
	"errors"
	"fmt"
	"os"
)

// AudioTrack is an embedded audio option exposed by the decoder.
// IDs belong to this player. Language may be empty or a platform language tag.
type AudioTrack struct {
	ID              int
	Label, Language string
}

// AudioTracks returns a snapshot in decoder order. It may be empty before
// preparation or when the platform does not expose audio choices.
func (p *Player) AudioTracks() []AudioTrack {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]AudioTrack, len(p.audio.Options))
	for i, a := range p.audio.Options {
		label := a.Label
		if label == "" {
			label = a.Language
		}
		if label == "" || label == "und" {
			label = fmt.Sprintf("Track %d", i+1)
		}
		out[i] = AudioTrack{ID: i + 1, Label: label, Language: a.Language}
	}
	return out
}

// SelectAudioTrack requests an option returned by AudioTracks. Changing
// tracks preserves playback and subtitle selection. Inspect State.AudioTrackID
// and State.AudioTrackErr for the decoder's response.
func (p *Player) SelectAudioTrack(id int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id == 0 {
		return os.ErrClosed
	}
	if id < 1 || id > len(p.audio.Options) {
		return errors.New("video: unknown audio track")
	}
	p.audioID = id
	p.audio.Err = nil
	p.wake.RequestRedraw()
	return nil
}
