//go:build !android && !sdl3 && (goiwayland || !goix11)

package goi

import "github.com/loissascha/goi/internal/backend/linuxui"

func init() {
	linuxui.RunUI = func(host linuxui.Host, options, draw any, transparent bool) error {
		a := NewApp(AppOptions{})
		defer a.cancel()
		a.active, a.surface, a.transparent = true, host, transparent
		return runWindow(options.(Options), draw.(func(*UI)), a)
	}
}
