package backend

import (
	"image"
	"time"

	"github.com/loissascha/goi/internal/subtitle"
)

// Video is one layout submission in content pixels, excluding the title bar.
type Video struct {
	AudioID       int // one-based option; zero leaves decoder default
	Volume, Speed float32
	ID, Serial    int32
	Source        string
	Box, Clip     image.Rectangle
	Play          bool
	Seek          time.Duration
	Detach        func()
	Subtitles     *subtitle.Track
}

type VideoState struct {
	Audio                                     AudioSelection
	Position, Duration                        time.Duration
	Ready, Playing, Buffering, Ended, Seeking bool
	Interrupted, EventDriven                  bool
	NextSubtitle                              time.Duration
	Err                                       error
}

type AudioOption struct{ Label, Language string }

type AudioSelection struct {
	Options  []AudioOption
	Selected int
	Err      error
}
