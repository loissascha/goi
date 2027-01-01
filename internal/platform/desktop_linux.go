//go:build !android && !sdl3

package platform

import (
	"fmt"
	"github.com/loissascha/goi/internal/a11y"
	"image"

	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/backend/linuxui"
	"github.com/loissascha/goi/internal/fileuri"
	"github.com/loissascha/goi/internal/layercfg"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/gles"
	"github.com/loissascha/goi/internal/render/software"
)

const ClientBars = true

type Graphics struct {
	history            render.History
	gpu                *gles.Device
	Video              VideoLayer
	SurfaceIdle        bool // compositor handles idle inhibition for this surface
	KeepAwake          bool // requested by the visible player this frame
	visible, suspended bool
}

// VideoLayer is owned by the optional video package, one per window.
type VideoLayer interface {
	Close()
	Suspend(bool)
	MediaKey(sym uint32, repeat bool)
}

func (r *Graphics) ShowVideo(v VideoLayer) {
	if r.Video != v {
		r.closeVideo()
		r.Video = v
		if r.suspended {
			v.Suspend(true)
		}
	}
	r.visible = true
}

func (r *Graphics) closeVideo() {
	if r.Video != nil {
		r.Video.Close()
		r.Video = nil
	}
}

func (r *Graphics) Name() (string, error) {
	if r.gpu != nil {
		return "gles: " + r.gpu.Name(), nil
	}
	return "software", nil
}

func Run(o *Window) error {
	bar, barHeight := o.Bar, o.BarHeight
	var err error
	in := &o.Input
	r := o.Graphics
	defer r.closeVideo()
	if err := o.checkRenderer("gles"); err != nil {
		return err
	}
	r.gpu, err = openDesktopGPU(o, gles.Open)
	if err != nil {
		return fmt.Errorf("goi: "+Backend+" gles: %w", err)
	}
	if r.gpu != nil {
		defer r.gpu.Close()
	}
	defer func() {
		if o.Frame.Atlas != nil {
			o.Close()
		}
	}()
	opts := linuxui.Options{Title: o.Title, AppID: o.AppID, Icon: o.Icon, Width: o.Width, Height: o.Height,
		Suspend: func(hidden bool) {
			r.suspended = hidden
			if r.Video != nil {
				r.Video.Suspend(hidden)
			}
		},
		AllowClose:  o.AllowClose,
		OnDemand:    o.OnDemand,
		WantSamples: in.WantSamples,
		WantPen:     in.WantPen, Pen: in.Pen,
		FileDrops:     o.OnDrop != nil,
		FrameInterval: o.FrameInterval, IdleInterval: o.IdleInterval,
		MinWidth: o.MinWidth, MinHeight: o.MinHeight, MaxWidth: o.MaxWidth, MaxHeight: o.MaxHeight,
		ForceClient: o.ClientDecorations, BarHeight: barHeight,
		Maximized: o.Maximized, Fullscreen: o.Fullscreen}
	if r.gpu != nil {
		opts.ReadPixels = r.gpu.ReadPixels
	}
	if o.App != nil {
		opts.SetWake, opts.Dispatch = o.App.SetWake, o.Dispatch
	}
	var driver backend.Driver
	cursor := func() linuxui.Cursor {
		if o.CursorHidden != nil && o.CursorHidden() {
			return linuxui.Hidden
		}
		return linuxCursor(o.Cursor())
	}
	run := func(opts linuxui.Options, draw func(linuxui.Frame) (*image.RGBA, bool, error)) error {
		return runLinux(opts, draw)
	}
	if o.App != nil && o.App.Surface != nil {
		run = o.App.Surface.(linuxui.Host)
	}
	err = run(opts, func(f linuxui.Frame) (*image.RGBA, bool, error) {
		if f.Window == nil {
			// A layer has no toplevel. Reject window-only operations before
			// they can be encoded against the wrong Wayland interface.
			unsupported := func() error { return layercfg.Feature }
			driver = backend.Driver{Backend: f.Backend, Title: func(string) error { return layercfg.Feature }, Minimize: unsupported, Maximize: unsupported, Restore: unsupported, Fullscreen: func(bool) error { return layercfg.Feature }}
		} else if driver.Title == nil {
			driver = backend.Driver{Backend: f.Backend, Title: f.Window.SetTitle, Minimize: f.Window.Minimize, Maximize: f.Window.Maximize, Restore: f.Window.Restore, Fullscreen: f.Window.SetFullscreen}
		}
		driver.DragFiles = f.DragFiles
		o.State(f.State.Maximized, f.State.Fullscreen, f.State.Focused)
		o.DecorationState(f.DesktopParent, f.BarHeight > 0)
		o.Open(driver, f.Copy)
		zoom := o.Scale
		if f.CoordinateScale > 0 {
			zoom *= f.CoordinateScale
		}
		scale := float32(f.Scale) * zoom
		if f.Scale120 != 0 {
			scale = float32(f.Scale120) / 120 * zoom
		}
		barPixels := f.Pixels(f.BarHeight)
		width, height := float32(f.Width)/zoom, float32(f.Height-f.BarHeight)/zoom
		bar.Layout(width, float32(f.BarHeight)/zoom, !o.FixedSize, f.State.Maximized)
		for _, e := range f.Events {
			if e.Kind == linuxui.Drop {
				if paths := fileuri.List(e.Text); len(paths) > 0 && o.OnDrop != nil {
					o.OnDrop(paths)
				}
				continue
			}
			handled, close, err := bar.Input(e, f, o.Captured(), zoom)
			if err != nil || close && o.AllowClose() {
				return nil, close, err
			}
			if handled {
				in.SetPosition(-1, -1)
				continue
			}
			if e.Kind == linuxui.Motion {
				e.Y -= float32(f.BarHeight)
			}
			if e.Kind == linuxui.Key && r.Video != nil {
				r.Video.MediaKey(e.Sym, e.Repeat)
			}
			if e.Kind == linuxui.Key && e.Ctrl && !e.Alt && !e.Super && !e.Shift && !e.Repeat && (e.Sym == 'v' || e.Sym == 'V') {
				if id := o.PasteTarget(); id != "" {
					f.Paste(id)
					continue
				}
			}
			linuxui.Deliver(in, e, zoom, height)
		}
		r.visible = false
		r.SurfaceIdle = f.Backend == "goiwayland" && f.InhibitIdle != nil
		r.KeepAwake = false
		if o.ReaderOrigin != nil && f.ScreenOrigin != nil {
			origin := a11y.Origin{}
			if x, y, ok := f.ScreenOrigin(); ok {
				origin = a11y.Origin{X: x, Y: y + int32(f.BarHeight), Scale: zoom}
			}
			o.ReaderOrigin(origin)
		}
		closed, err := o.Draw(f.Pixels(f.Width), f.Pixels(f.Height)-barPixels, width, height, scale)
		if r.Video != nil && f.InhibitIdle != nil {
			f.InhibitIdle(r.KeepAwake)
		}
		if !r.visible {
			r.closeVideo()
		}
		if err == nil && !closed {
			if f.TextInput != nil && in.EditorID != nil {
				id, password := in.EditorID()
				x, y, w, h := in.TextCaret()
				f.TextInput(id, password, in.Multiline(), [4]int{int(x * zoom), int(y*zoom) + f.BarHeight, max(1, int(w*zoom)), max(1, int(h*zoom))})
			}
			f.SetCursor(bar.Cursor(o.Captured(), cursor))
			if err := o.PaintBar(barPixels); err != nil {
				return nil, false, err
			}
			if o.Frame.Video.Pixels != nil {
				o.Frame.Video.Box = o.Frame.Video.Box.Add(image.Pt(0, barPixels))
			}
			if r.gpu != nil {
				dirty, err := r.gpu.RenderSurface(o.Frame, &r.history)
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
		return fmt.Errorf("goi: "+Backend+": %w", err)
	}
	return nil
}

func linuxCursor(c Cursor) linuxui.Cursor {
	// wp_cursor_shape_device_v1.shape in public cursor order.
	return [...]linuxui.Cursor{1, 4, 9, 26, 8, 27, 29, 28, 16, 17, 13, 15, 6}[c]
}
