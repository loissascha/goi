//go:build goicocoa && !sdl3

package goi

import (
	"fmt"
	"math"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/loissascha/goi/internal/cocoa"
)

const Backend = "goicocoa"

type renderBackend struct {
	history  frameHistory
	gpu      *cocoa.Metal
	commands []cocoa.MetalBatch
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
		bar.configure(&opts, barHeight, o.Scale, s.window)
	} else {
		barHeight = 0
	}
	w, err := cocoa.Open(opts)
	if err != nil {
		return err
	}
	defer w.Close()
	s.window.DesktopParent = w.Parent
	s.driver = windowDriver{title: w.Title, minimize: w.Minimize, maximize: w.Maximize, restore: w.Restore, fullscreen: w.Fullscreen}
	s.copyText = cocoa.Copy
	var dispatch func() bool
	if s.app != nil {
		dispatch = s.app.dispatch
		if s.app.wakeWindow == nil {
			s.app.setWake(cocoa.Wake)
		}
	}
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
		if r.atlas.img != nil && o.OnClose != nil {
			o.OnClose(r)
		}
	}()
	clock := newCocoaClock(o)
	var cursors []cocoa.CursorRect
	draw := func(f cocoa.Frame) (bool, error) {
		if !f.Focused && s.window.Focused {
			s.focus = ""
			s.cancelDrag()
			bar.inside, bar.consumed, bar.pressed = false, false, 0
		}
		s.window.Focused, s.window.Maximized, s.window.Fullscreen = f.Focused, f.Maximized, f.Fullscreen
		top := float32(barHeight)
		if f.Fullscreen {
			top = 0
		}
		s.window.ClientDecorated = top > 0
		scale := float32(f.Scale) * o.Scale
		width, height := float32(f.Width)/o.Scale, (float32(f.Height)-top)/o.Scale
		bar.layout(width, top/o.Scale, s.window)
		for _, e := range f.Events {
			if e.Kind == cocoa.Blur || e.Kind == cocoa.Leave {
				bar.inside = false
				if e.Kind == cocoa.Blur {
					bar.consumed, bar.pressed = false, 0
				}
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
			handled, closed, err := bar.input(e, s, o.Scale)
			if closed || err != nil {
				return closed, err
			}
			if !handled {
				e.Y -= top
				s.cocoaEvent(e, o.Scale, height)
			}
		}
		// Native events interrupt an idle wait. Keep queued widget actions
		// until the next permitted frame, even across several event batches.
		if !clock.begin(time.Now(), len(f.Events) > 0 || f.LiveResize, f.LiveResize || f.DisplayTick) {
			return false, nil
		}
		if r.atlas.img == nil || s.cache.size != max(1, int(math.Round(float64(s.theme.FontSize*scale)))) {
			r.atlas.reset()
		}
		topPixels := int(math.Round(float64(top) * f.Scale))
		r.begin(int(math.Round(f.Width*f.Scale)), int(math.Round(f.Height*f.Scale))-topPixels, scale)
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
			changed, err := r.renderMetal(f.Scale)
			if !changed {
				clock.unchanged()
			} else {
				clock.quiet = 0
			}
			return false, err
		}
		dirty := r.history.render(r)
		if dirty.Empty() {
			clock.unchanged()
			return false, nil
		}
		clock.quiet = 0
		return false, w.Present(f, r.pixels, dirty)
	}
	for {
		closed, err := w.Step(clock.next, clock.next == clock.earliest, dispatch, draw)
		if err != nil || closed {
			return err
		}
	}
}

type cocoaClock struct {
	interval, idle time.Duration
	earliest, next time.Time
	quiet, grace   int
	explicit       bool
}

func newCocoaClock(o Options) cocoaClock {
	c := cocoaClock{interval: o.FrameInterval, idle: o.IdleInterval, next: time.Now(), explicit: o.FrameInterval > 0}
	if !c.explicit {
		c.interval = time.Second / 60
		// Avoid reducing the rate of animations which occasionally
		// produce identical frames. An explicit cadence always wins.
		if c.idle == 0 {
			c.idle = 100 * time.Millisecond
			c.grace = 8
		}
	}
	return c
}

func (c *cocoaClock) begin(now time.Time, input, nativeFrame bool) bool {
	if input {
		c.quiet = 0
	}
	if now.Before(c.earliest) && (!nativeFrame || c.explicit) {
		c.next = c.earliest
		return false
	}
	c.earliest = now.Add(c.interval)
	c.next = c.earliest
	return true
}

func (c *cocoaClock) unchanged() {
	if c.quiet < c.grace {
		c.quiet++
		return
	}
	if c.idle > c.interval {
		c.next = c.earliest.Add(c.idle - c.interval)
	}
}

func cocoaCursors(dst []cocoa.CursorRect, targets []target, zoom, top float32, bar *titleBar) []cocoa.CursorRect {
	for _, button := range bar.buttons[:bar.count] {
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

var cocoaKeys = map[string]key{
	"\uf700": keyUp, "\uf701": keyDown,
	"\r": keyEnter, "\x03": keyEnter, " ": keySpace, "\x7f": keyBackspace,
	"\uf728": keyDelete, "\uf702": keyLeft, "\uf703": keyRight, "\uf729": keyHome, "\uf72b": keyEnd,
}

var cocoaCommandKeys = map[string]key{
	"a": keySelectAll, "c": keyCopy, "x": keyCut,
	"\uf702": keyHome, "\uf703": keyEnd, "\x7f": keyDeleteToStart, "\uf728": keyDeleteToEnd,
}

var cocoaOptionKeys = map[string]key{
	"\uf702": keyWordLeft, "\uf703": keyWordRight, "\x7f": keyDeleteWordLeft, "\uf728": keyDeleteWordRight,
}

func (s *windowState) cocoaEvent(e cocoa.Event, zoom, height float32) {
	switch e.Kind {
	case cocoa.Leave, cocoa.Blur:
		// A drag may continue outside the view until mouse-up.
		s.x, s.y = -1, -1
		if e.Kind == cocoa.Blur {
			s.focus = ""
			s.cancelDrag()
		}
	case cocoa.Paste:
		if s.focus == e.Target && s.editing() {
			s.send(s.focus, action{text: e.Text})
		}
	case cocoa.Down, cocoa.Up:
		s.button(e.X/zoom, e.Y/zoom, e.Kind == cocoa.Down)
	case cocoa.RightDown:
		s.contextClick(e.X/zoom, e.Y/zoom)
	case cocoa.Move, cocoa.Drag:
		s.motion(e.X/zoom, e.Y/zoom)
	case cocoa.Scroll:
		s.x, s.y = e.X/zoom, e.Y/zoom
		if e.Precise {
			s.wheel(e.ScrollY / zoom)
		} else {
			s.wheel(e.ScrollY * s.theme.Height)
		}
	case cocoa.Key:
		if e.Command {
			if k := cocoaCommandKeys[e.Text]; k != keyNone {
				s.send(s.focus, action{key: k, shift: e.Shift})
			}
			return
		}
		if k := cocoaOptionKeys[e.Text]; e.Option && k != keyNone {
			s.send(s.focus, action{key: k, shift: e.Shift})
			return
		}
		switch e.Text {
		case "\t", "\x19":
			s.tab(e.Shift, height)
		case "\x1b":
			s.escape()
		default:
			if k := cocoaKeys[e.Text]; k != keyNone && !(e.Repeat && k == keySpace) {
				s.send(s.focus, action{key: k, shift: e.Shift})
			}
			if ch, _ := utf8.DecodeRuneInString(e.Text); e.Text != "" && unicode.IsPrint(ch) {
				s.send(s.focus, action{text: e.Text})
			}
		}
	}
}
