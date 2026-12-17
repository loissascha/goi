//go:build !ios && !sdl3 && !gogpu

package platform

import (
	"testing"

	"github.com/loissascha/goi/internal/backend/cocoa"
	"github.com/loissascha/goi/internal/titlebar"
)

func TestCocoaTitleBarCursorClip(t *testing.T) {
	bar := titlebar.Bar{}
	target := func(i int) (Target, bool) {
		return Target{Box: titlebar.Rect{Y: -10, W: 40, H: 30}, Cursor: Text}, i == 0
	}
	cursors := cocoaCursors(nil, target, 1, 40, &bar)
	if len(cursors) != 1 || cursors[0].Shape != cocoa.Text || cursors[0].Y != 40 || cursors[0].H != 20 {
		t.Fatalf("scrolled cursor overlaps title bar: %+v", cursors)
	}
}
