// Package platform connects the build-selected window system to Goi.
// The UI owns widget state and callbacks; the platform owns the event loop
// and the lifetime of the graphics device.
package platform

type App struct {
	Surface any
	Group   *Group
	Name    string
	Tray    bool
	Wake    <-chan struct{}
	SetWake func(func())
	HasWake func() bool
	Quit    func()
}
