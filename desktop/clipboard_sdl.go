//go:build sdl3

package desktop

import (
	"context"
	"errors"

	"github.com/loissascha/goi/internal/backend/sdl3"
)

func init() {
	windowClipboard = func(ctx context.Context, mime string, write bool, data []byte) ([]byte, error, bool) {
		b, err, ok := sdl3.Clipboard(ctx, mime, write, data, clipboardLimit)
		if errors.Is(err, sdl3.ErrNoFormat) {
			err = ErrClipboardFormat
		}
		return b, err, ok
	}
}
