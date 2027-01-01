//go:build !linux || android

package theme

import (
	"errors"
	"github.com/loissascha/goi"
)

// WatchGlobal currently supports Linux desktop sessions.
func WatchGlobal(func(*goi.Theme, error)) (func(), error) { return nil, errors.ErrUnsupported }
