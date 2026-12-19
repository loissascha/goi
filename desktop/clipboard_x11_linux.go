//go:build !android && !sdl3 && !gogpu && (goix11 || !goiwayland)

package desktop

import (
	"context"
	"errors"
	"os"

	"github.com/loissascha/goi/internal/backend/x11"
)

func init() {
	nativeClipboard = func(ctx context.Context, mime string, write bool, data []byte) ([]byte, error) {
		if os.Getenv("DISPLAY") == "" || os.Getenv("WAYLAND_DISPLAY") != "" && !x11.Active() {
			return helperClipboard(ctx, mime, write, data)
		}
		out, err := x11.Clipboard(ctx, mime, write, data, clipboardLimit)
		if errors.Is(err, x11.ErrNoFormat) {
			return nil, ErrClipboardFormat
		}
		return out, err
	}
}
