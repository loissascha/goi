//go:build !linux

package desktop

import "context"

func pick(context.Context, FileDialog, bool, string) ([]string, error) { return nil, ErrUnsupported }
func OpenURL(context.Context, string) error                            { return ErrUnsupported }
func OpenFile(context.Context, string) error                           { return ErrUnsupported }
func Notify(context.Context, string, string, string) error             { return ErrUnsupported }
func NewTray(context.Context, TrayIcon) (*Tray, error)                 { return nil, ErrUnsupported }
