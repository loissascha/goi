//go:build !ios && !sdl3 && !gogpu

package desktop

import (
	"context"
	"sync"

	"github.com/loissascha/goi/internal/backend/cocoa"
)

// NewTray and Close dispatch to the AppKit thread. A menu takes precedence
// over primary activation, following NSStatusItem click behavior.
func NewTray(ctx context.Context, icon TrayIcon) (*Tray, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	activated := make(chan struct{}, 1)
	actions := make(chan func(), 32)
	done := make(chan struct{})
	activate := func() {
		select {
		case activated <- struct{}{}:
		default:
		}
	}
	var build func([]MenuItem) func(cocoa.Menu)
	build = func(items []MenuItem) func(cocoa.Menu) {
		if len(items) == 0 {
			return nil
		}
		return func(m cocoa.Menu) {
			for _, item := range items {
				if item.Separator {
					m.Separator()
					continue
				}
				m.Add(item.Label, item.Disabled, item.Checkable, item.Checked, func(on bool) {
					fn := item.Action
					if item.Checkable && item.OnToggle != nil {
						fn = func() { item.OnToggle(on) }
					}
					if fn != nil {
						select {
						case actions <- fn:
						default:
						}
					}
				}, build(item.Submenu))
			}
		}
	}
	t, err := cocoa.NewTray(ctx, icon.Title, icon.Image, activate, build(icon.Menu))
	if err != nil {
		return nil, err
	}
	closeTray := sync.OnceFunc(func() { t.Close(); close(done) })
	return &Tray{Activated: activated, Actions: actions, Done: done, close: func() error { closeTray(); return nil }}, nil
}
