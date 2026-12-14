//go:build !linux && (!darwin || !goicocoa || sdl3)

package desktop

import "context"

func NewTray(context.Context, TrayIcon) (*Tray, error) { return nil, ErrUnsupported }
