//go:build goiwayland && !sdl3

package goi

import (
	"fmt"
	"image"

	"github.com/loissascha/goi/internal/backend/wayland"
	"github.com/loissascha/goi/internal/fileuri"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/gles"
	"github.com/loissascha/goi/internal/render/software"
)

const Backend = "goiwayland"

type renderBackend struct {
	history render.History
	gpu     *gles.Device
}

func (r *Renderer) Name() (string, error) {
	if r.gpu != nil {
		return "gles: " + r.gpu.Name(), nil
	}
	return "software", nil
}
func Vulkan(*Renderer) (VulkanContext, bool) { return VulkanContext{}, false }

func run(o Options, s *windowState) error {
	defer s.cache.close()
	bar, barHeight, err := newTitleBar(o, s.theme)
	if err != nil {
		return err
	}
	in := s.backendInput()
	r := &Renderer{}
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
		if r.frame.Atlas != nil && o.OnClose != nil {
			o.OnClose(r)
		}
	}()
	opts := wayland.Options{Title: o.Title, AppID: o.AppID, Icon: o.Icon, Width: o.Width, Height: o.Height,
		FileDrops:     o.OnDrop != nil,
		FrameInterval: o.FrameInterval, IdleInterval: o.IdleInterval,
		MinWidth: o.MinWidth, MinHeight: o.MinHeight, MaxWidth: o.MaxWidth, MaxHeight: o.MaxHeight,
		ForceClient: o.Decorations == DecorationsClient, BarHeight: barHeight,
		Maximized: o.Maximized, Fullscreen: o.Fullscreen}
	if s.app != nil {
		opts.SetWake, opts.Dispatch = s.app.setWake, s.app.dispatch
	}
	err = wayland.Run(opts, func(f wayland.Frame) (*image.RGBA, bool, error) {
		if s.driver.Title == nil {
			s.driver = windowDriver{Title: f.Window.SetTitle, Minimize: f.Window.Minimize, Maximize: f.Window.Maximize, Restore: f.Window.Restore, Fullscreen: f.Window.SetFullscreen}
		}
		s.window.Maximized, s.window.Fullscreen, s.window.Focused = f.State.Maximized, f.State.Fullscreen, f.State.Focused
		s.window.ClientDecorated = f.BarHeight > 0
		s.window.DesktopParent = f.DesktopParent
		s.copyText = f.Copy
		scale := float32(f.Scale) * o.Scale
		width, height := float32(f.Width)/o.Scale, float32(f.Height-f.BarHeight)/o.Scale
		bar.Layout(width, float32(f.BarHeight)/o.Scale, s.window.Resizable, s.window.Maximized)
		for _, e := range f.Events {
			if e.Kind == wayland.Drop {
				if paths := fileuri.List(e.Text); len(paths) > 0 && o.OnDrop != nil {
					o.OnDrop(paths)
				}
				continue
			}
			handled, close, err := bar.Input(e, f, s.capture != "", o.Scale)
			if err != nil || close {
				return nil, close, err
			}
			if handled {
				s.x, s.y = -1, -1
				continue
			}
			if e.Kind == wayland.Motion {
				e.Y -= float32(f.BarHeight)
			}
			if e.Kind == wayland.Key && e.Ctrl && (e.Sym == 'v' || e.Sym == 'V') && s.editing() {
				f.Paste(s.focus)
			} else {
				wayland.Deliver(&in, e, o.Scale, height)
			}
		}
		s.beginFrame(r, f.Width*f.Scale, (f.Height-f.BarHeight)*f.Scale, scale)
		closed, _, err := s.draw(r, width, height, scale)
		if err == nil && !closed {
			f.SetCursor(bar.Cursor(s.capture != "", s.waylandCursor))
			if err := bar.paint(r, s, f.BarHeight*f.Scale); err != nil {
				return nil, false, err
			}
			if r.gpu != nil {
				dirty, err := r.gpu.Render(&r.frame, &r.history)
				if err != nil {
					return nil, false, err
				}
				f.Damage(dirty)
			} else {
				f.Damage(software.Redraw(&r.frame, &r.history))
			}
		}
		return r.frame.Pixels, closed, err
	})
	if err != nil {
		return fmt.Errorf("goi: goiwayland: %w", err)
	}
	return nil
}

func (s *windowState) waylandCursor() wayland.Cursor {
	id := s.capture
	if id == "" {
		id = s.hit(s.x, s.y)
	}
	for _, t := range s.targets {
		if t.id == id {
			if t.edit {
				return wayland.Text
			}
			if t.slider {
				return wayland.ResizeHorizontal
			}
			return wayland.Pointer
		}
	}
	return wayland.Default
}
