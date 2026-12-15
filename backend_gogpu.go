//go:build !sdl3 && !goiwayland && !(darwin && goicocoa)

package goi

import (
	"github.com/gogpu/gogpu"
	"github.com/gogpu/wgpu"
	native "github.com/loissascha/goi/internal/backend/gogpu"
	wgpupresent "github.com/loissascha/goi/internal/render/wgpu"
)

const Backend = "native"

type renderBackend struct{ presenter wgpupresent.Presenter }

// Device returns the borrowed wgpu device. Do not release it.
func (r *Renderer) Device() *wgpu.Device  { return r.presenter.Device() }
func (r *Renderer) Name() (string, error) { return r.presenter.Name() }

func run(o Options, s *windowState) error {
	r := &Renderer{}
	return native.Run(s.backendConfig(o), func(ctx *gogpu.Context, device *wgpu.Device, w, h int, scale float32) (bool, error) {
		r.presenter.Bind(ctx, device)
		s.beginFrame(r, w, h, scale)
		closed, _, err := s.draw(r, float32(w)/scale, float32(h)/scale, scale)
		if err == nil {
			err = r.presenter.Present(&r.frame)
		}
		return closed, err
	}, func() {
		s.cache.close()
		if r.Device() != nil && o.OnClose != nil {
			o.OnClose(r)
		}
		r.presenter.Close()
	})
}

// Vulkan exposes borrowed native handles when the selected API is Vulkan.
func Vulkan(r *Renderer) (VulkanContext, bool) {
	v := r.Device().HAL().Vulkan
	return VulkanContext{v.Instance, v.PhysicalDevice, v.Device, v.QueueFamilyIndex, v.GetInstanceProcAddr}, v.Device != 0 && v.GetInstanceProcAddr != 0
}
