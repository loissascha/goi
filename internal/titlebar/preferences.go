//go:build !sdl3

package titlebar

import (
	"slices"
	"sync/atomic"

	"github.com/loissascha/goi/internal/appearance"
)

// FollowButtons starts on the first visible client layout, after decoration
// negotiation. Native bars, layer surfaces and fullscreen-only windows never
// consult the selector. Workers only publish; layout and input share one owner.
func (b *Bar) FollowButtons(wake func()) func() {
	var stop func()
	b.updateButtons = func() {
		var pending atomic.Pointer[appearance.Layout]
		stop = watchButtons(func(layout appearance.Layout) {
			pending.Store(&layout)
			wake()
		})
		initial, _ := appearance.WindowButtons()
		b.style.Left, b.style.Right = initial.Left, initial.Right
		b.updateButtons = nil
		if stop != nil {
			b.updateButtons = func() {
				if pending.Load() == nil {
					return
				}
				layout := pending.Swap(nil)
				if slices.Equal(layout.Left, b.style.Left) && slices.Equal(layout.Right, b.style.Right) {
					return
				}
				// Consume any outstanding release without activating a moved button.
				b.Pressed = 0
				b.style.Left, b.style.Right = layout.Left, layout.Right
			}
		}
	}
	return func() {
		if stop != nil {
			stop()
		}
	}
}
