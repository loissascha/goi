// Package layer hosts Goi widgets on native Wayland desktop surfaces.
// Explicit requests never open application windows or fall back to X11.
package layer

import (
	"errors"
	"image"
	"math"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/layercfg"
)

type Layer = layercfg.Layer
type Anchor = layercfg.Anchor
type Keyboard = layercfg.Keyboard
type Margins = layercfg.Margins
type Output = layercfg.Output

// Placement positions a popup relative to its anchor. Offset is applied
// in logical coordinates (+X right, +Y down). The compositor may flip or slide.
type Placement = layercfg.Placement
type Side = layercfg.Side
type Alignment = layercfg.Alignment

const (
	Below Side = iota
	Above
	Left
	Right
)
const (
	Center Alignment = iota
	Start            // left for vertical placement, top for horizontal placement
	End
)

const (
	Background Layer = iota
	Bottom
	Top
	Overlay
)
const (
	AnchorTop Anchor = 1 << iota
	AnchorBottom
	AnchorLeft
	AnchorRight
)
const (
	KeyboardNone Keyboard = iota
	KeyboardExclusive
	KeyboardOnDemand
)

var (
	ErrUnsupported         = layercfg.Unsupported
	ErrProtocolUnavailable = layercfg.Protocol
	ErrUnsupportedFeature  = layercfg.Feature
	ErrOutputUnavailable   = layercfg.Missing
	ErrInvalidOptions      = layercfg.Invalid
	ErrDisconnected        = layercfg.Disconnected
	ErrStopped             = errors.New("goi/layer: app already stopped or running")
)

// Options uses logical surface coordinates. Zero width or height requires
// anchoring both opposing edges. Set either OutputID or Output, or neither
// for compositor placement. Nil InputRegion accepts the whole surface;
// a non-nil empty slice makes it click-through.
type Options struct {
	Placement                    Placement // Popup only. Zero means centered below.
	NativeTooltips               bool      // Present UI.Tooltip in a click-through popup when available.
	TooltipPlacement             Placement
	Namespace, Output            string
	OutputID                     uint32
	Layer                        Layer
	Anchor                       Anchor
	Width, Height, ExclusiveZone int
	Margins                      Margins
	Keyboard                     Keyboard
	InputRegion                  []image.Rectangle
	Transparent                  bool
	Renderer                     string
	Theme                        *goi.Theme
	Font                         []byte
	OnClose                      func()
	// OnKey may consume navigation keys before the focused widget.
	OnKey func(Key) bool
}

type Key string

const (
	Escape Key = "Escape"
	Enter  Key = "Enter"
	Up     Key = "Up"
	Down   Key = "Down"
)

func (o Options) config() layercfg.Config {
	return layercfg.Config{Placement: o.Placement, Namespace: o.Namespace, Output: o.Output, OutputID: o.OutputID, Layer: o.Layer, Anchor: o.Anchor, Width: o.Width, Height: o.Height, ExclusiveZone: o.ExclusiveZone, Margins: o.Margins, Keyboard: o.Keyboard, InputRegion: slices.Clone(o.InputRegion)}
}

// RoundedRegion returns merged scanlines for a rounded rectangle.
func RoundedRegion(r image.Rectangle, radius int) []image.Rectangle {
	out := []image.Rectangle{}
	if r.Empty() || r.Min.X < 0 || r.Min.Y < 0 || r.Max.X > 32768 || r.Max.Y > 32768 {
		return out
	}
	radius = max(0, min(radius, r.Dx()/2, r.Dy()/2))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		dy := float64(radius-min(y-r.Min.Y, r.Max.Y-1-y)) - .5
		dx := 0
		if dy > 0 {
			dx = radius - int(math.Round(math.Sqrt(float64(radius*radius)-dy*dy)))
		}
		if n := len(out); n != 0 && out[n-1].Min.X == r.Min.X+dx {
			out[n-1].Max.Y++
			continue
		}
		out = append(out, image.Rect(r.Min.X+dx, y, r.Max.X-dx, y+1))
	}
	return out
}

// App serializes UI, output and posted callbacks. Configure callbacks before
// Run. A shell keeps running with zero surfaces until Quit.
type App struct {
	display   any
	OnOutputs func([]Output)
	// OnError receives asynchronous open/update failures. Without it Run
	// returns the first failure. Display and rendering errors always end Run.
	OnError                func(error)
	mu                     sync.Mutex
	queue                  []func() error
	wake                   func()
	started, stopped, quit bool
}

func NewApp() *App { return &App{} }
func (a *App) enqueue(fn func() error) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stopped {
		return false
	}
	a.queue = append(a.queue, fn)
	if len(a.queue) == 1 && a.wake != nil {
		a.wake()
	}
	return true
}

// Post schedules a short callback from any goroutine. Redraw only the
// affected surfaces. Never block waiting for another UI callback.
func (a *App) Post(fn func()) bool {
	return fn != nil && a.enqueue(func() error { fn(); return nil })
}
func (a *App) Quit() { a.Post(func() { a.quit = true }) }
func (a *App) dispatch() (bool, error) {
	a.mu.Lock()
	q := a.queue
	a.queue = nil
	a.mu.Unlock()
	for _, fn := range q {
		if err := fn(); err != nil {
			if a.OnError == nil {
				return true, err
			}
			a.OnError(err)
		}
		if a.quit {
			break
		}
	}
	return a.quit, nil
}

// Run starts the owner loop once. Call on the main goroutine.
func (a *App) Run() error {
	a.mu.Lock()
	if a.started {
		a.mu.Unlock()
		return ErrStopped
	}
	a.started = true
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.stopped = true; a.queue = nil; a.mu.Unlock() }()
	return a.run()
}

// Run displays one layer until closed.
func Run(o Options, draw func(*goi.UI)) error {
	a := NewApp()
	close := o.OnClose
	o.OnClose = func() {
		if close != nil {
			close()
		}
		a.Quit()
	}
	if _, err := a.Open(o, draw); err != nil {
		return err
	}
	return a.Run()
}

type nativeView interface {
	SetInputRegion([]image.Rectangle) error
	Close()
	Redraw()
	Update(layercfg.Config) error
}

// Surface methods enqueue operations and may be called by workers.
type Surface struct {
	redraw         atomic.Bool
	theme          goi.Theme
	app            *App
	opts           Options
	frame          func(*goi.UI)
	view           nativeView
	closed, hiding bool
	parent         *Surface
	anchor         image.Rectangle
	grab           bool
	tip            *Surface
	tipFallback    bool
	tipInfo        *goi.TooltipInfo
}

// Open schedules creation; validation is synchronous, native errors are
// reported by Run or OnError. Options' font and theme must remain immutable.
func (a *App) Open(o Options, draw func(*goi.UI)) (*Surface, error) {
	return a.open(o, draw, nil, image.Rectangle{}, false)
}

// Popup opens an xdg_popup outside the parent's clip. Options.Placement
// defaults to below the anchor. Request a grab only for a user gesture.
func (s *Surface) Popup(anchor image.Rectangle, grab bool, o Options, draw func(*goi.UI)) (*Surface, error) {
	if anchor.Empty() || o.Width <= 0 || o.Height <= 0 {
		return nil, ErrInvalidOptions
	}
	return s.app.open(o, draw, s, anchor, grab)
}
func (a *App) open(o Options, draw func(*goi.UI), parent *Surface, anchor image.Rectangle, grab bool) (*Surface, error) {
	cfg := o.config()
	if draw == nil || cfg.Validate() != nil || !o.TooltipPlacement.Valid() {
		return nil, ErrInvalidOptions
	}
	o.InputRegion = cfg.InputRegion
	s := &Surface{app: a, opts: o, frame: draw, parent: parent, anchor: anchor, grab: grab}
	if !a.enqueue(s.show) {
		return nil, ErrStopped
	}
	return s, nil
}
func (s *Surface) finish() {
	s.view = nil
	if !s.hiding && !s.closed {
		s.closed = true
		if f := s.opts.OnClose; f != nil {
			f()
		}
	}
}
func (s *Surface) Close() {
	s.app.Post(func() {
		if s.view != nil {
			s.view.Close()
		} else {
			s.finish()
		}
	})
}
func (s *Surface) hide() {
	if s.view != nil {
		s.hiding = true
		s.view.Close()
		s.hiding = false
	}
}

// Hide releases native and widget resources. Show rebuilds them using the
// same callback and application-owned state.
func (s *Surface) Hide() { s.app.Post(s.hide) }
func (s *Surface) Show() { s.app.enqueue(s.show) }

// SetInputRegion replaces the clickable area of a layer or popup. Pass nil
// to restore normal input or an empty slice to let every click through.
func (s *Surface) SetInputRegion(region []image.Rectangle) error {
	cfg := layercfg.Config{Width: 1, Height: 1, InputRegion: region}
	if err := cfg.Validate(); err != nil {
		return err
	}
	rects := slices.Clone(region)
	if !s.app.enqueue(func() error {
		s.opts.InputRegion = rects
		if s.view != nil {
			return s.view.SetInputRegion(rects)
		}
		return nil
	}) {
		return ErrStopped
	}
	return nil
}
func (s *Surface) RequestRedraw() {
	if s.redraw.Swap(true) {
		return
	}
	s.app.Post(func() {
		s.redraw.Store(false)
		if s.view != nil {
			s.view.Redraw()
		}
	})
}

// SetTheme changes the next frame, retaining widget focus and input state.
func (s *Surface) SetTheme(t goi.Theme) error {
	if !(t.Height > 0 && t.FontSize > 0 && t.Padding >= 0 && t.Gap >= 0) {
		return ErrInvalidOptions
	}
	if !s.app.Post(func() {
		s.theme = t
		s.opts.Theme = &s.theme
		if s.view != nil {
			s.view.Redraw()
		}
	}) {
		return ErrStopped
	}
	return nil
}

// Update changes layer properties. Output and namespace changes recreate
// the surface. Renderer, theme, font, transparency and callbacks are retained.
func (s *Surface) Update(o Options) error {
	cfg := o.config()
	if cfg.Validate() != nil || s.parent != nil {
		return ErrInvalidOptions
	}
	if !s.app.enqueue(func() error {
		if s.closed {
			return nil
		}
		old := s.opts
		recreate := old.Namespace != o.Namespace || old.Output != o.Output || old.OutputID != o.OutputID
		if s.view != nil && !recreate {
			if err := s.view.Update(cfg); err != nil {
				return err
			}
		}
		old.Output, old.OutputID, old.Namespace = o.Output, o.OutputID, o.Namespace
		old.Layer, old.Anchor, old.Width, old.Height = o.Layer, o.Anchor, o.Width, o.Height
		old.ExclusiveZone, old.Margins, old.Keyboard, old.InputRegion = o.ExclusiveZone, o.Margins, o.Keyboard, cfg.InputRegion
		s.opts = old
		if recreate && s.view != nil {
			s.hide()
			return s.show()
		}
		return nil
	}) {
		return ErrStopped
	}
	return nil
}
