//go:build !ios && !sdl3

package platform

import (
	"fmt"
	"math"
	"time"

	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/backend/cocoa"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/metal"
	"github.com/loissascha/goi/internal/render/software"
	"github.com/loissascha/goi/internal/titlebar"
)

const Backend = "goicocoa"

const ClientBars = true

type Graphics struct {
	history     render.History
	gpu         *cocoa.Metal
	videoWindow *cocoa.Window
}

func (r *Graphics) CocoaWindow() *cocoa.Window { return r.videoWindow }

func (r *Graphics) PresentVideo(v cocoa.Video) cocoa.VideoState {
	if r.videoWindow == nil {
		return cocoa.VideoState{Err: fmt.Errorf("video: requires a live Cocoa window")}
	}
	return r.videoWindow.PresentVideo(v)
}

func (r *Graphics) Name() (string, error) {
	if r.gpu != nil {
		return "metal: " + r.gpu.Name(), nil
	}
	return "software", nil
}

func (a *App) StartLoop() (wait, stop func(), err error) {
	stopServices := func() {}
	// Without a tray, defer connecting to the display until the first open.
	if a.Tray {
		if err := cocoa.Start(a.Name); err != nil {
			return nil, nil, err
		}
		a.SetWake(cocoa.Wake)
		stopServices = cocoa.StartServices()
	}
	wait = func() {
		// Once initialized, keep pumping AppKit between windows as well.
		if a.HasWake() {
			cocoa.Wait(a.Quit)
		} else {
			<-a.Wake
		}
	}
	return wait, func() { a.SetWake(nil); stopServices() }, nil
}

func Run(o *Window) (runErr error) {
	if o.App != nil && o.App.Group != nil {
		return o.App.Group.submit(o)
	}
	l, err := openCocoa(o)
	if err != nil {
		return err
	}
	defer func() { runErr = closeCocoa(o, l) }()
	for !l.Closed && l.Err == nil {
		cocoa.StepWindows([]*cocoa.Loop{l})
	}
	return l.Err
}

func openCocoa(o *Window) (*cocoa.Loop, error) {
	if err := o.checkRenderer("metal"); err != nil {
		return nil, err
	}
	bar, barHeight := o.Bar, o.BarHeight

	opts := cocoa.Options{
		AllowClose:  o.AllowClose,
		DisplaySync: o.FrameInterval <= 0,
		Title:       o.Title, Icon: o.Icon, Width: o.Width, Height: o.Height, Fixed: o.FixedSize,
		MinWidth: o.MinWidth, MinHeight: o.MinHeight, MaxWidth: o.MaxWidth, MaxHeight: o.MaxHeight,
		Maximized: o.Maximized, Fullscreen: o.Fullscreen, FileDrops: o.OnDrop != nil,
	}
	if o.App != nil {
		opts.AppName = o.App.Name
		opts.Quit = o.App.Quit
	}
	if o.ClientDecorations {
		bar.Configure(&opts, barHeight, o.Scale, !o.FixedSize, false)
	} else {
		barHeight = 0
	}
	w, err := cocoa.Open(opts)
	if err != nil {
		return nil, err
	}
	w.HandlesCloseKey = o.Input.HandlesCloseKey
	w.Routing = o.Input.Navigate != nil

	driver := backend.Driver{DragFiles: w.DragFiles, Title: w.Title, Minimize: w.Minimize, Maximize: w.Maximize, Restore: w.Restore, Fullscreen: w.Fullscreen}
	o.Open(driver, cocoa.Copy)
	l := &cocoa.Loop{Window: w, Clock: cocoa.NewClock(o.FrameInterval, o.IdleInterval)}
	in := &o.Input
	r := o.Graphics
	r.gpu, err = openDesktopGPU(o, w.NewMetal)
	if err != nil {
		w.Close()
		return nil, err
	}
	if o.App != nil {
		l.Dispatch = o.Dispatch
		if o.App.Group != nil {
			o.App.SetWake(w.RequestFrame)
		} else if !o.App.HasWake() {
			o.App.SetWake(cocoa.Wake)
		}
	}
	clock := &l.Clock
	clock.OnDemand = o.OnDemand
	var cursors []cocoa.CursorRect
	var focused bool
	l.Draw = func(f cocoa.Frame) (bool, error) {
		if !f.Focused && focused {
			in.Blur()
			bar.Leave(true)
		}
		focused = f.Focused
		o.State(f.Maximized, f.Fullscreen, f.Focused)
		top := float32(barHeight)
		if f.Fullscreen {
			top = 0
		}
		o.DecorationState(w.Parent, top > 0)
		scale := float32(f.Scale) * o.Scale
		width, height := float32(f.Width)/o.Scale, (float32(f.Height)-top)/o.Scale
		bar.Layout(width, top/o.Scale, !o.FixedSize, f.Maximized)
		for _, e := range f.Events {
			if e.Kind == cocoa.Blur || e.Kind == cocoa.Leave {
				bar.Leave(e.Kind == cocoa.Blur)
			}
			if e.RequestsPaste() {
				if id := o.PasteTarget(); f.Focused && id != "" {
					w.Paste(id)
					continue
				}
			}
			if len(e.Paths) > 0 && o.OnDrop != nil {
				o.OnDrop(e.Paths)
				continue
			}
			handled, closed, err := bar.Input(e, driver, o.Captured(), o.Scale)
			if err != nil || closed && o.AllowClose() {
				return closed, err
			}
			if handled {
				in.SetPosition(-1, -1)
				continue
			}

			e.Y -= top
			cocoa.Deliver(in, e, o.Scale, height)
		}
		// Native events interrupt an idle wait. Keep queued widget actions
		// until the next permitted frame, even across several event batches.
		if !clock.Begin(time.Now(), len(f.Events) > 0 || f.LiveResize, f.LiveResize || f.DisplayTick) {
			return false, nil
		}
		topPixels := int(math.Round(float64(top) * f.Scale))
		w.BeginVideoFrame(f, topPixels)
		r.videoWindow = w
		closed, err := o.Draw(int(math.Round(f.Width*f.Scale)), int(math.Round(f.Height*f.Scale))-topPixels, width, height, scale)
		r.videoWindow = nil
		w.EndVideoFrame()
		if err != nil || closed {
			return closed, err
		}
		if err := o.PaintBar(topPixels); err != nil {
			return false, err
		}
		cursors = cocoaCursors(cursors[:0], o.Target, o.Scale, top, bar)
		w.SetCursors(cursors)
		w.SetEditor(o.Editor())
		if in.EditorID != nil {
			id, password := in.EditorID()
			x, y, _, h := in.TextCaret()
			if password {
				id = ""
			}
			w.InputCaret(id, x*o.Scale, top+y*o.Scale, h*o.Scale)
		}
		if o.Reader != nil {
			w.Accessibility(o.Reader, o.Scale, top)
		}
		if r.gpu != nil {
			changed, err := metal.Present(r.gpu, o.Frame, &r.history, f.Scale)
			if !changed {
				clock.Unchanged()
			} else {
				clock.Changed()
			}
			return false, err
		}
		dirty := software.Redraw(o.Frame, &r.history)
		if dirty.Empty() {
			clock.Unchanged()
			return false, nil
		}
		clock.Changed()
		return false, w.Present(f, o.Frame.Pixels, dirty)
	}
	return l, nil
}

func closeCocoa(o *Window, l *cocoa.Loop) error {
	defer l.Window.Close()
	if o.App != nil && o.App.Group != nil {
		o.App.SetWake(nil)
	}
	if o.Frame.Atlas != nil {
		o.Close()
	}
	if gpu := o.Graphics.gpu; gpu != nil {
		if err := gpu.Close(); l.Err == nil {
			return err
		}
	}
	return l.Err
}

func cocoaCursors(dst []cocoa.CursorRect, target func(int) (Target, bool), zoom, top float32, bar *titlebar.Bar) []cocoa.CursorRect {
	for _, button := range bar.Buttons[:bar.Count] {
		b := button.Bounds
		dst = append(dst, cocoa.CursorRect{X: float64(b.X * zoom), Y: float64(b.Y * zoom), W: float64(b.W * zoom), H: float64(b.H * zoom), Shape: cocoa.Pointer})
	}
	for i := 0; ; i++ {
		t, ok := target(i)
		if !ok {
			break
		}
		shape := [...]cocoa.Cursor{cocoa.Arrow, cocoa.Pointer, cocoa.Text, cocoa.ResizeHorizontal, cocoa.Crosshair, cocoa.ResizeVertical, cocoa.Arrow, cocoa.Arrow, cocoa.Grab, cocoa.Grabbing, cocoa.Grab, cocoa.NotAllowed, cocoa.Arrow}[t.Cursor]
		b := t.Box
		// A scrolled widget must not install a cursor over the title bar.
		y := max(0, b.Y)
		if h := b.Y + b.H - y; h > 0 {
			dst = append(dst, cocoa.CursorRect{X: float64(b.X * zoom), Y: float64(top + y*zoom), W: float64(b.W * zoom), H: float64(h * zoom), Shape: shape})
		}
	}
	return dst
}
