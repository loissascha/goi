//go:build goicocoa && !sdl3

package goi

import (
	"fmt"
	"math"
	"time"

	"github.com/loissascha/goi/internal/backend/cocoa"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/metal"
	"github.com/loissascha/goi/internal/render/software"
)

const Backend = "goicocoa"

type renderBackend struct {
	history render.History
	gpu     *cocoa.Metal
}

func (r *Renderer) Name() (string, error) {
	if r.gpu != nil {
		return "metal: " + r.gpu.Name(), nil
	}
	return "software", nil
}
func Vulkan(*Renderer) (VulkanContext, bool) { return VulkanContext{}, false }

func (a *App) startLoop() (wait, stop func(), err error) {
	stopServices := func() {}
	// Without a tray, defer connecting to the display until the first open.
	if a.tray != nil {
		if err := cocoa.Start(a.options.Name); err != nil {
			return nil, nil, err
		}
		a.setWake(cocoa.Wake)
		stopServices = cocoa.StartServices()
	}
	wait = func() {
		// Once initialized, keep pumping AppKit between windows as well.
		if a.wakeWindow != nil {
			cocoa.Wait(a.Quit)
		} else {
			<-a.wake
		}
	}
	return wait, func() { a.setWake(nil); stopServices() }, nil
}

func run(o Options, s *windowState) (runErr error) {
	defer s.cache.close()
	if o.Renderer != "" && o.Renderer != "software" && o.Renderer != "metal" {
		return fmt.Errorf("goi: goicocoa supports software or metal, got %q", o.Renderer)
	}
	bar, barHeight, err := newTitleBar(o, s.theme)
	if err != nil {
		return err
	}
	opts := cocoa.Options{
		DisplaySync: o.FrameInterval <= 0,
		Title:       o.Title, Icon: o.Icon, Width: o.Width, Height: o.Height, Fixed: o.FixedSize,
		MinWidth: o.MinWidth, MinHeight: o.MinHeight, MaxWidth: o.MaxWidth, MaxHeight: o.MaxHeight,
		Maximized: o.Maximized, Fullscreen: o.Fullscreen, FileDrops: o.OnDrop != nil,
	}
	if s.app != nil {
		opts.AppName = s.app.options.Name
		opts.Quit = s.app.Quit
	}
	if o.Decorations == DecorationsClient {
		bar.Configure(&opts, barHeight, o.Scale, s.window.Resizable, s.window.Maximized)
	} else {
		barHeight = 0
	}
	w, err := cocoa.Open(opts)
	if err != nil {
		return err
	}
	defer w.Close()
	s.window.DesktopParent = w.Parent
	s.driver = windowDriver{Title: w.Title, Minimize: w.Minimize, Maximize: w.Maximize, Restore: w.Restore, Fullscreen: w.Fullscreen}
	s.copyText = cocoa.Copy
	var dispatch func() bool
	if s.app != nil {
		dispatch = s.app.dispatch
		if s.app.wakeWindow == nil {
			s.app.setWake(cocoa.Wake)
		}
	}
	in := s.backendInput()
	r := &Renderer{}
	if o.Renderer == "metal" {
		r.gpu, err = w.NewMetal()
		if err != nil {
			return err
		}
		defer func() {
			if err := r.gpu.Close(); runErr == nil {
				runErr = err
			}
		}()
	}
	defer func() {
		if r.frame.Atlas != nil && o.OnClose != nil {
			o.OnClose(r)
		}
	}()
	clock := cocoa.NewClock(o.FrameInterval, o.IdleInterval)
	var cursors []cocoa.CursorRect
	draw := func(f cocoa.Frame) (bool, error) {
		if !f.Focused && s.window.Focused {
			s.focus = ""
			s.cancelDrag()
			bar.Leave(true)
		}
		s.window.Focused, s.window.Maximized, s.window.Fullscreen = f.Focused, f.Maximized, f.Fullscreen
		top := float32(barHeight)
		if f.Fullscreen {
			top = 0
		}
		s.window.ClientDecorated = top > 0
		scale := float32(f.Scale) * o.Scale
		width, height := float32(f.Width)/o.Scale, (float32(f.Height)-top)/o.Scale
		bar.Layout(width, top/o.Scale, s.window.Resizable, s.window.Maximized)
		for _, e := range f.Events {
			if e.Kind == cocoa.Blur || e.Kind == cocoa.Leave {
				bar.Leave(e.Kind == cocoa.Blur)
			}
			if e.Kind == cocoa.Key && e.Command && e.Text == "v" {
				if f.Focused && s.editing() {
					w.Paste(s.focus)
				}
				continue
			}
			if len(e.Paths) > 0 && o.OnDrop != nil {
				o.OnDrop(e.Paths)
				continue
			}
			handled, closed, err := bar.Input(e, s.driver, s.capture != "", o.Scale)
			if closed || err != nil {
				return closed, err
			}
			if handled {
				s.x, s.y = -1, -1
				continue
			}

			e.Y -= top
			cocoa.Deliver(&in, e, o.Scale, height)
		}
		// Native events interrupt an idle wait. Keep queued widget actions
		// until the next permitted frame, even across several event batches.
		if !clock.Begin(time.Now(), len(f.Events) > 0 || f.LiveResize, f.LiveResize || f.DisplayTick) {
			return false, nil
		}
		topPixels := int(math.Round(float64(top) * f.Scale))
		s.beginFrame(r, int(math.Round(f.Width*f.Scale)), int(math.Round(f.Height*f.Scale))-topPixels, scale)
		closed, _, err := s.draw(r, width, height, scale)
		if err != nil || closed {
			return closed, err
		}
		if err := bar.paint(r, s, topPixels); err != nil {
			return false, err
		}
		cursors = cocoaCursors(cursors[:0], s.targets, o.Scale, top, &bar)
		w.SetCursors(cursors)
		w.SetEditor(s.focus != "" && s.focus == s.editor, s.selection.anchor != s.selection.cursor)
		if r.gpu != nil {
			changed, err := metal.Present(r.gpu, &r.frame, &r.history, f.Scale)
			if !changed {
				clock.Unchanged()
			} else {
				clock.Changed()
			}
			return false, err
		}
		dirty := software.Redraw(&r.frame, &r.history)
		if dirty.Empty() {
			clock.Unchanged()
			return false, nil
		}
		clock.Changed()
		return false, w.Present(f, r.frame.Pixels, dirty)
	}
	for {
		closed, err := clock.Step(w, dispatch, draw)
		if err != nil || closed {
			return err
		}
	}
}

func cocoaCursors(dst []cocoa.CursorRect, targets []target, zoom, top float32, bar *titleBar) []cocoa.CursorRect {
	for _, button := range bar.Buttons[:bar.Count] {
		b := button.Bounds
		dst = append(dst, cocoa.CursorRect{X: float64(b.X * zoom), Y: float64(b.Y * zoom), W: float64(b.W * zoom), H: float64(b.H * zoom), Shape: cocoa.Pointer})
	}
	for _, t := range targets {
		shape := cocoa.Pointer
		if t.edit {
			shape = cocoa.Text
		} else if t.slider {
			shape = cocoa.ResizeHorizontal
		}
		b := t.box
		// A scrolled widget must not install a cursor over the title bar.
		y := max(0, b.Y)
		if h := b.Y + b.H - y; h > 0 {
			dst = append(dst, cocoa.CursorRect{X: float64(b.X * zoom), Y: float64(top + y*zoom), W: float64(b.W * zoom), H: float64(h * zoom), Shape: shape})
		}
	}
	return dst
}
