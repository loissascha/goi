//go:build goix11 && !goiwayland && !sdl3

package platform

import "github.com/loissascha/goi/internal/backend/x11"

const Backend = "goix11"

var runLinux = x11.Run
