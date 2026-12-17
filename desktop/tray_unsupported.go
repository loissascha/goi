//go:build !linux && (!darwin || ios || sdl3 || gogpu) && (!windows || !goiwin32 || sdl3 || gogpu)

package desktop

import "context"

func NewTray(context.Context, TrayIcon) (*Tray, error) { return nil, ErrUnsupported }
