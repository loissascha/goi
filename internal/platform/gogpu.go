//go:build !sdl3 && (gogpu || (!linux && !darwin && !windows && !js) || android || ios)

package platform

import (
	"github.com/gogpu/gogpu"
	"github.com/gogpu/wgpu"
	native "github.com/loissascha/goi/internal/backend/gogpu"
	wgpupresent "github.com/loissascha/goi/internal/render/wgpu"
)

const Backend = "native"

const ClientBars = false

type Graphics struct{ presenter wgpupresent.Presenter }

// Device returns the borrowed wgpu device. Do not release it.
func (r *Graphics) Device() *wgpu.Device { return r.presenter.Device() }

func (r *Graphics) Name() (string, error) { return r.presenter.Name() }

func Run(o *Window) error {
	r := o.Graphics
	var setWake func(func())
	if o.OnDemand && o.App != nil {
		setWake = o.App.SetWake
	}
	return native.Run(o.Config, setWake, func(ctx *gogpu.Context, device *wgpu.Device, w, h int, scale float32) (bool, error) {
		r.presenter.Bind(ctx, device)
		closed, err := o.Draw(w, h, float32(w)/scale, float32(h)/scale, scale)
		if err == nil {
			err = r.presenter.Present(o.Frame)
		}
		return closed, err
	}, func() {
		if r.Device() != nil {
			o.Close()
		}
		r.presenter.Close()
	})
}

// Vulkan exposes borrowed native handles when the selected API is Vulkan.
func Vulkan(r *Graphics) (VulkanContext, bool) {
	v := r.Device().HAL().Vulkan
	return VulkanContext{v.Instance, v.PhysicalDevice, v.Device, v.QueueFamilyIndex, v.GetInstanceProcAddr}, v.Device != 0 && v.GetInstanceProcAddr != 0
}
