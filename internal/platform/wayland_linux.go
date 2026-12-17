//go:build goiwayland && !goix11 && !sdl3

package platform

import "github.com/loissascha/goi/internal/backend/wayland"

const Backend = "goiwayland"

var runLinux = wayland.Run
