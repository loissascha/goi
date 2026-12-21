//go:build (!darwin && !linux && !windows && !js) || (android && !cgo) || ios

package sound

import (
	"context"
	"errors"
)

func (*Sound) open(context.Context) (func() error, error) {
	return nil, errors.New("sound: unsupported platform")
}
