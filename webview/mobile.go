//go:build (android || ios) && !sdl3

package webview

import (
	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/backend/mobile"
	"github.com/loissascha/goi/internal/webhost"
)

const interactive = false

type phone struct{ *mobile.Browser }

func open(_ *goi.Renderer, id int64, _ goi.Waker) (driver, error) {
	return phone{&mobile.Browser{ID: id}}, nil
}
func (a phone) hide()  { a.Hide() }
func (a phone) close() { a.Close() }
func (a phone) update(_ *goi.UI, _ *goi.Renderer, f webhost.Frame, _ goi.Rect, _ goi.Pointer) State {
	return a.Update(f)
}
