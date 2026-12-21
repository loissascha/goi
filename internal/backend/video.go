package backend

import (
	"image"
	"time"

	"github.com/loissascha/goi/internal/subtitle"
)

// Video is one layout submission in content pixels, excluding the title bar.
type Video struct {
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
	Position, Duration                        time.Duration
	Ready, Playing, Buffering, Ended, Seeking bool
	Interrupted, EventDriven                  bool
	NextSubtitle                              time.Duration
	Err                                       error
}
