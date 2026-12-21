//go:build !sdl3 && !gogpu

package platform

import (
	"fmt"

	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/backend/web"
)

const Backend = "goiweb"
const ClientBars = false

type Graphics struct {
	name   string
	window *web.Window
}

func (g *Graphics) PresentVideo(v backend.Video) backend.VideoState {
	if g.window == nil {
		return backend.VideoState{Err: fmt.Errorf("video: requires a live web window")}
	}
	return g.window.PresentVideo(v)
}

func (g *Graphics) Name() (string, error) {
	if g.name == "" {
		return "software", nil
	}
	return g.name, nil
}
func Vulkan(*Graphics) (VulkanContext, bool) { return VulkanContext{}, false }

func Run(o *Window) error {
	if o.Renderer != "" && o.Renderer != "software" && o.Renderer != "webgl2" {
		return fmt.Errorf("goi: goiweb supports software and webgl2, got %q", o.Renderer)
	}
	defer func() {
		if o.Frame.Atlas != nil {
			o.Close()
		}
	}()
	w := web.Window{Config: o.Config, Wake: o.App.Wake, OnDemand: o.OnDemand, FrameInterval: o.FrameInterval, OnDrop: o.OnDropDocuments}
	o.Graphics.window = &w
	defer func() { o.Graphics.window = nil }()
	return w.Run(o.Frame, func(width, height int, scale float32) (bool, error) {
		o.Graphics.name = w.Renderer
		return o.Draw(width, height, float32(width)/scale, float32(height)/scale, scale)
	})
}
