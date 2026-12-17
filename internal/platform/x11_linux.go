//go:build !android && !sdl3 && !gogpu && goix11 && !goiwayland

package platform

import "github.com/loissascha/goi/internal/backend/x11"

const Backend = "goix11"

var runLinux = x11.Run
