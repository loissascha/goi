package backend

import (
	"image"
	"time"
)

// Video is one layout submission in content pixels, excluding the title bar.
type Video struct {
	ID, Serial int32
	Source     string
	Box, Clip  image.Rectangle
	Play       bool
	Seek       time.Duration
	Detach     func()
}

type VideoState struct {
	Position, Duration                        time.Duration
	Ready, Playing, Buffering, Ended, Seeking bool
	Interrupted, EventDriven                  bool
	Err                                       error
}
