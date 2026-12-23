//go:build (android || ios) && !sdl3

package platform

import (
	"runtime"

	"github.com/loissascha/goi/internal/backend/mobile"
)

const Backend = "goi" + runtime.GOOS
const ClientBars = false

type Graphics struct{ window *mobile.Window }

func (g *Graphics) Name() (string, error) {
	if g.window != nil {
		return g.window.RendererName(), nil
	}
	return "software", nil
}

func Run(o *Window) error {
	w := &mobile.Window{
		Config: o.Config, Frame: o.Frame, Draw: o.Draw, Wake: o.App.Wake,
		OnDemand: o.OnDemand, Interval: o.FrameInterval,
	}
	o.Graphics.window = w
	defer func() {
		if o.Frame.Atlas != nil {
			o.Close()
		}
		o.Graphics.window = nil
	}()
	return mobile.Run(w)
}
