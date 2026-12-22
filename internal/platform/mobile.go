//go:build (android || ios) && !gogpu && !sdl3

package platform

import (
	"runtime"

	"github.com/loissascha/goi/internal/backend/mobile"
)

const Backend = "goi" + runtime.GOOS
const ClientBars = false

type Graphics struct{}

func (*Graphics) Name() (string, error)      { return "software", nil }
func Vulkan(*Graphics) (VulkanContext, bool) { return VulkanContext{}, false }

func Run(o *Window) error {
	defer func() {
		if o.Frame.Atlas != nil {
			o.Close()
		}
	}()
	return mobile.Run(&mobile.Window{
		Config: o.Config, Frame: o.Frame, Draw: o.Draw, Wake: o.App.Wake,
		OnDemand: o.OnDemand, Interval: o.FrameInterval,
	})
}
