//go:build goiwayland && !sdl3

package titlebar

import (
	"testing"

	"github.com/loissascha/goi/internal/backend/wayland"
)

func TestTitleBarResize(t *testing.T) {
	b := Bar{style: Style{ResizeMargin: 5}}
	b.Layout(250, 40, true, false)
	b.x, b.y, b.inside = 249, 99, true
	if b.resizeEdge(100) != wayland.Bottom|wayland.Right {
		t.Fatal("missed bottom-right")
	}
	b.Layout(250, 40, true, true)
	if b.resizeEdge(100) != 0 {
		t.Fatal("maximized resize")
	}
}
