//go:build !ios && !sdl3 && !gogpu

package desktop

import (
	"context"
	"errors"

	"github.com/loissascha/goi/internal/backend/cocoa"
)

func init() {
	nativeClipboard = func(ctx context.Context, mime string, write bool, data []byte) ([]byte, error) {
		b, err := cocoa.Clipboard(ctx, mime, write, data, clipboardLimit)
		if errors.Is(err, cocoa.ErrNoFormat) {
			return nil, ErrClipboardFormat
		}
		return b, err
	}
}
