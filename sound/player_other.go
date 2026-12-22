//go:build (!darwin && !linux && !windows && !js) || ((android || ios) && !cgo)

package sound

import (
	"context"
	"errors"
)

func (*Sound) open(context.Context) (func() error, error) {
	return nil, errors.New("sound: unsupported platform")
}
