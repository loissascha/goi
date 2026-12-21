//go:build ((!windows || !amd64) && (!linux || android)) || gogpu || sdl3

package video

import (
	"context"
	"image"
	"time"
)

func decodeFrame(context.Context, string, time.Duration, image.Point) (Frame, error) {
	return Frame{}, ErrUnsupported
}
