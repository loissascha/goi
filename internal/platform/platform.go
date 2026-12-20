// Package platform connects the build-selected window system to Goi.
// The UI owns widget state and callbacks; the platform owns the event loop
// and the lifetime of the graphics device.
package platform

type App struct {
	Group   *Group
	Name    string
	Tray    bool
	Wake    <-chan struct{}
	SetWake func(func())
	HasWake func() bool
	Quit    func()
}

type VulkanContext struct {
	Instance, PhysicalDevice, Device uintptr
	GraphicsFamily                   uint32
	GetInstanceProcAddr              uintptr
}
