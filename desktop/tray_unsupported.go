//go:build !linux && ((!darwin && !windows) || ios || sdl3)

package desktop

import "context"

func NewTray(context.Context, TrayIcon) (*Tray, error) { return nil, ErrUnsupported }
