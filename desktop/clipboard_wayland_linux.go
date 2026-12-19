//go:build !android && !sdl3 && !gogpu && (goiwayland || !goix11)

package desktop

import (
	"context"
	"errors"

	"github.com/loissascha/goi/internal/backend/wayland"
)

func init() {
	windowClipboard = func(ctx context.Context, mime string, write bool, data []byte) ([]byte, error, bool) {
		b, err, active := wayland.Clipboard(ctx, mime, write, data, clipboardLimit)
		if errors.Is(err, wayland.ErrNoFormat) {
			err = ErrClipboardFormat
		}
		if errors.Is(err, wayland.ErrUnavailable) {
			err = ErrUnavailable
		}
		return b, err, active
	}
}
