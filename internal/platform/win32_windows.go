//go:build !sdl3 && !gogpu

package platform

import (
	"fmt"
	"image"
	"runtime"

	"github.com/loissascha/goi/desktop"
	"github.com/loissascha/goi/internal/backend/win32"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/software"
)

const Backend = "goiwin32"
const ClientBars = true

// Keep USER32 and input-method thread state on one OS thread across
// successive windows. Each standalone Run also locks for its own lifetime.
func (a *App) StartLoop() (wait, stop func(), err error) {
	runtime.LockOSThread()
	return func() { <-a.Wake }, runtime.UnlockOSThread, nil
}

type Graphics struct {
	history     render.History
	videoWindow *win32.Window
}

func (g *Graphics) VideoWindow() *win32.Window { return g.videoWindow }

func (*Graphics) Name() (string, error)      { return "software", nil }
func Vulkan(*Graphics) (VulkanContext, bool) { return VulkanContext{}, false }

func Run(o *Window) error {
	if o.Renderer != "" && o.Renderer != "software" {
		return fmt.Errorf("goi: goiwin32 supports software, got %q", o.Renderer)
	}
	w := win32.Window{Config: o.Config, AppID: o.AppID, DarkCaption: desktop.PrefersDark(),
		OnDemand:      o.OnDemand,
		FrameInterval: o.FrameInterval, IdleInterval: o.IdleInterval, OnDrop: o.OnDrop}
	if o.ClientDecorations {
		w.Bar, w.BarHeight = o.Bar, o.BarHeight
	}
	if o.App != nil {
		w.SetWake = o.App.SetWake
	}
	if err := w.Create(); err != nil {
		return fmt.Errorf("goi: goiwin32: %w", err)
	}
	defer w.Destroy()
	defer func() {
		if o.Frame.Atlas != nil {
			o.Close()
		}
	}()
	parent := fmt.Sprintf("win32:%x", w.Handle())
	return w.Run(func(width, height int, scale float32) (*image.RGBA, image.Rectangle, bool, error) {
		o.DecorationState(parent, w.Top() > 0)
		o.Graphics.videoWindow = &w
		closed, err := o.Draw(width, height, float32(width)/scale, float32(height)/scale, scale)
		o.Graphics.videoWindow = nil
		if closed || err != nil {
			return nil, image.Rectangle{}, closed, err
		}
		if err := o.PaintBar(w.Top()); err != nil {
			return nil, image.Rectangle{}, false, err
		}
		w.SetCursor(int(o.Cursor()))
		damage := software.Redraw(o.Frame, &o.Graphics.history)
		return o.Frame.Pixels, damage, false, nil
	})
}
