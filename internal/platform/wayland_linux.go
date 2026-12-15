//go:build goiwayland && !sdl3

package platform

import (
	"fmt"
	"image"

	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/backend/wayland"
	"github.com/loissascha/goi/internal/fileuri"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/gles"
	"github.com/loissascha/goi/internal/render/software"
)

const Backend = "goiwayland"

const ClientBars = true

type Graphics struct {
	history render.History
	gpu     *gles.Device
}

func (r *Graphics) Name() (string, error) {
	if r.gpu != nil {
		return "gles: " + r.gpu.Name(), nil
	}
	return "software", nil
}

func Vulkan(*Graphics) (VulkanContext, bool) { return VulkanContext{}, false }

func Run(o *Window) error {
	bar, barHeight := o.Bar, o.BarHeight
	var err error
	in := &o.Input
	r := o.Graphics
	switch o.Renderer {
	case "", "software":
	case "gles":
		r.gpu, err = gles.Open()
		if err != nil {
			return fmt.Errorf("goi: goiwayland gles: %w", err)
		}
		defer r.gpu.Close()
	default:
		return fmt.Errorf("goi: goiwayland supports software or gles, got %q", o.Renderer)
	}
	defer func() {
		if o.Frame.Atlas != nil {
			o.Close()
		}
	}()
	opts := wayland.Options{Title: o.Title, AppID: o.AppID, Icon: o.Icon, Width: o.Width, Height: o.Height,
		FileDrops:     o.OnDrop != nil,
		FrameInterval: o.FrameInterval, IdleInterval: o.IdleInterval,
		MinWidth: o.MinWidth, MinHeight: o.MinHeight, MaxWidth: o.MaxWidth, MaxHeight: o.MaxHeight,
		ForceClient: o.ClientDecorations, BarHeight: barHeight,
		Maximized: o.Maximized, Fullscreen: o.Fullscreen}
	if o.App != nil {
		opts.SetWake, opts.Dispatch = o.App.SetWake, o.Dispatch
	}
	var driver backend.Driver
	cursor := func() wayland.Cursor { return waylandCursor(o.Cursor()) }
	err = wayland.Run(opts, func(f wayland.Frame) (*image.RGBA, bool, error) {
		if driver.Title == nil {
			driver = backend.Driver{Title: f.Window.SetTitle, Minimize: f.Window.Minimize, Maximize: f.Window.Maximize, Restore: f.Window.Restore, Fullscreen: f.Window.SetFullscreen}
		}
		o.State(f.State.Maximized, f.State.Fullscreen, f.State.Focused)
		o.DecorationState(f.DesktopParent, f.BarHeight > 0)
		o.Open(driver, f.Copy)
		scale := float32(f.Scale) * o.Scale
		width, height := float32(f.Width)/o.Scale, float32(f.Height-f.BarHeight)/o.Scale
		bar.Layout(width, float32(f.BarHeight)/o.Scale, !o.FixedSize, f.State.Maximized)
		for _, e := range f.Events {
			if e.Kind == wayland.Drop {
				if paths := fileuri.List(e.Text); len(paths) > 0 && o.OnDrop != nil {
					o.OnDrop(paths)
				}
				continue
			}
			handled, close, err := bar.Input(e, f, o.Captured(), o.Scale)
			if err != nil || close {
				return nil, close, err
			}
			if handled {
				in.SetPosition(-1, -1)
				continue
			}
			if e.Kind == wayland.Motion {
				e.Y -= float32(f.BarHeight)
			}
			if e.Kind == wayland.Key && e.Ctrl && (e.Sym == 'v' || e.Sym == 'V') {
				if id := o.PasteTarget(); id != "" {
					f.Paste(id)
					continue
				}
			}
			wayland.Deliver(in, e, o.Scale, height)
		}
		closed, err := o.Draw(f.Width*f.Scale, (f.Height-f.BarHeight)*f.Scale, width, height, scale)
		if err == nil && !closed {
			f.SetCursor(bar.Cursor(o.Captured(), cursor))
			if err := o.PaintBar(f.BarHeight * f.Scale); err != nil {
				return nil, false, err
			}
			if r.gpu != nil {
				dirty, err := r.gpu.Render(o.Frame, &r.history)
				if err != nil {
					return nil, false, err
				}
				f.Damage(dirty)
			} else {
				f.Damage(software.Redraw(o.Frame, &r.history))
			}
		}
		return o.Frame.Pixels, closed, err
	})
	if err != nil {
		return fmt.Errorf("goi: goiwayland: %w", err)
	}
	return nil
}

func waylandCursor(c Cursor) wayland.Cursor {
	switch c {
	case Pointer:
		return wayland.Pointer
	case Text:
		return wayland.Text
	case ResizeHorizontal:
		return wayland.ResizeHorizontal
	}
	return wayland.Default
}
