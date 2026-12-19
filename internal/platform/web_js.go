//go:build !sdl3 && !gogpu

package platform

import (
	"fmt"
	"image"

	"github.com/loissascha/goi/internal/backend/web"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/software"
)

const Backend = "goiweb"
const ClientBars = false

type Graphics struct{ history render.History }

func (*Graphics) Name() (string, error)      { return "software", nil }
func Vulkan(*Graphics) (VulkanContext, bool) { return VulkanContext{}, false }

func Run(o *Window) error {
	if o.Renderer != "" && o.Renderer != "software" {
		return fmt.Errorf("goi: goiweb supports software, got %q", o.Renderer)
	}
	defer func() {
		if o.Frame.Atlas != nil {
			o.Close()
		}
	}()
	w := web.Window{Config: o.Config, Wake: o.App.Wake, OnDemand: o.OnDemand, FrameInterval: o.FrameInterval}
	return w.Run(func(width, height int, scale float32) (*image.RGBA, image.Rectangle, bool, error) {
		closed, err := o.Draw(width, height, float32(width)/scale, float32(height)/scale, scale)
		if closed || err != nil {
			return nil, image.Rectangle{}, closed, err
		}
		damage := software.Redraw(o.Frame, &o.Graphics.history)
		return o.Frame.Pixels, damage, false, nil
	})
}
