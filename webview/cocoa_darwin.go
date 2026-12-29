//go:build !ios && !sdl3

package webview

import (
	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/backend/cocoa"
	"github.com/loissascha/goi/internal/webhost"
)

const interactive = false

type apple struct{ *cocoa.Browser }

func open(r *goi.Renderer, _ int64, _ goi.Waker) (driver, error) {
	if r.CocoaWindow() == nil {
		return nil, ErrUnsupported
	}
	b, err := r.CocoaWindow().NewBrowser()
	return apple{b}, err
}
func (a apple) hide()  { a.Hide() }
func (a apple) close() { a.Close() }
func (a apple) update(_ *goi.UI, _ *goi.Renderer, f webhost.Frame, _ goi.Rect, _ goi.Pointer) State {
	return a.Update(f)
}
