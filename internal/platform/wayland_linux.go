//go:build !android && !sdl3 && !gogpu && goiwayland && !goix11

package platform

import "github.com/loissascha/goi/internal/backend/wayland"

const Backend = "goiwayland"

var runLinux = wayland.Run
