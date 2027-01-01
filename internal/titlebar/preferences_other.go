//go:build !sdl3 && (!linux || android)

package titlebar

import "github.com/loissascha/goi/internal/appearance"

func watchButtons(func(appearance.Layout)) func() { return nil }
