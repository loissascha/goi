//go:build !linux && (!darwin || ios || sdl3 || gogpu) && (!windows || !goiwin32 || sdl3 || gogpu)

package desktop

import "context"

func pick(context.Context, FileDialog, bool, string) ([]string, error) { return nil, ErrUnsupported }
func OpenURL(context.Context, string) error                            { return ErrUnsupported }
func OpenFile(context.Context, string) error                           { return ErrUnsupported }
func Notify(context.Context, string, string, string) error             { return ErrUnsupported }
