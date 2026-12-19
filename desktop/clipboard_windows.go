//go:build !sdl3 && !gogpu

package desktop

import (
	"context"
	"errors"

	"github.com/loissascha/goi/internal/backend/win32"
)

func init() { nativeClipboard = windowsClipboard }

func windowsClipboard(ctx context.Context, mime string, write bool, data []byte) ([]byte, error) {
	if mime == "text/uri-list" && write {
		var err error
		data, err = encodeDropFiles(localPaths(data))
		if err != nil {
			return nil, err
		}
	}
	var dib []byte
	if mime == "image/png" && write {
		dib = pngDIB(data)
	}
	b, err := win32.Clipboard(ctx, mime, write, data, dib)
	if mime == "image/png" && !write && errors.Is(err, win32.ErrNoFormat) {
		for _, kind := range []string{"DIBV5", "DIB"} {
			b, err = win32.Clipboard(ctx, kind, false, nil, nil)
			if err == nil {
				return dibPNG(b)
			}
			if !errors.Is(err, win32.ErrNoFormat) {
				return nil, err
			}
		}
	}
	if errors.Is(err, win32.ErrNoFormat) {
		return nil, ErrClipboardFormat
	}
	if err == nil && !write && mime == "text/uri-list" {
		paths, err := decodeDropFiles(b)
		if err != nil {
			return nil, err
		}
		return fileList(paths)
	}
	return b, err
}
