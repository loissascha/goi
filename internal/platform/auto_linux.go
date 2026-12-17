//go:build !android && !sdl3 && !gogpu && ((!goiwayland && !goix11) || (goiwayland && goix11))

package platform

import (
	"errors"
	"image"
	"os"

	"github.com/loissascha/goi/internal/backend/linuxui"
	"github.com/loissascha/goi/internal/backend/wayland"
	"github.com/loissascha/goi/internal/backend/x11"
)

const Backend = "goilinux"

func runLinux(o linuxui.Options, draw func(linuxui.Frame) (*image.RGBA, bool, error)) error {
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") != "" {
		return x11.Run(o, draw)
	}
	err := wayland.Run(o, draw)
	// Never replay callbacks on another backend after a window has opened.
	if !errors.Is(err, wayland.ErrUnavailable) || os.Getenv("DISPLAY") == "" {
		return err
	}
	if xerr := x11.Run(o, draw); xerr != nil {
		return errors.Join(err, xerr)
	}
	return nil
}
