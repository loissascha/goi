//go:build !sdl3

package goi

import (
	"fmt"
	"image"
	"math"
	"slices"
	"time"
	"unicode"

	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/render/software"
)

// HeadlessOptions configures a software-rendered test window. Width and
// Height are logical units (default 720 x 520). The defaults are scale 1,
// Dark, embedded Go Regular and 2000-01-01 12:00 UTC.
type HeadlessOptions struct {
	Router        *Router
	Width, Height int
	Scale         float32
	Theme         *Theme
	Font          []byte
	Time          time.Time
}

// Headless runs ordinary frame callbacks without opening a desktop window.
// Use it on one goroutine. Input is queued until the next Draw.
type Headless struct {
	s             windowState
	r             Renderer
	in            backend.Input
	width, height int
	scale         float32
	size          image.Point
	clipboard     string
	closed        bool
}

// NewHeadless prepares a window. Draw once before targeting any controls.
// Call Close when finished, even when the application requests a close.
func NewHeadless(o HeadlessOptions, frame func(*UI)) (*Headless, error) {
	if frame == nil {
		return nil, fmt.Errorf("goi: nil headless frame")
	}
	if o.Width == 0 {
		o.Width = 720
	}
	if o.Height == 0 {
		o.Height = 520
	}
	if o.Scale == 0 {
		o.Scale = 1
	}
	if o.Time.IsZero() {
		o.Time = time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC)
	}
	w, h := math.Round(float64(o.Width)*float64(o.Scale)), math.Round(float64(o.Height)*float64(o.Scale))
	if !(o.Width > 0 && o.Height > 0 && w >= 1 && h >= 1 && w <= 16384 && h <= 16384 && w*h <= 32<<20) {
		return nil, fmt.Errorf("goi: invalid headless size %dx%d at scale %g", o.Width, o.Height, o.Scale)
	}
	t := Dark()
	if o.Theme != nil {
		t = *o.Theme
	}
	if t.Height <= 0 || t.FontSize <= 0 || t.Padding < 0 || t.Gap < 0 {
		return nil, fmt.Errorf("goi: invalid headless theme dimensions")
	}
	cache, err := newTextCache(o.Font)
	if err != nil {
		return nil, err
	}
	v := &Headless{width: o.Width, height: o.Height, size: image.Pt(int(w), int(h)), scale: o.Scale}
	v.r.headless = true
	s := &v.s
	if err := s.attachRouter(o.Router, true); err != nil {
		cache.close()
		return nil, err
	}
	s.theme, s.cache, s.frame = t, cache, frame
	now := o.Time
	s.clock = &now
	s.x, s.y = -1, -1
	s.window = WindowState{Focused: true, Backend: "headless"}
	noop := func() error { return nil }
	s.driver = windowDriver{Title: func(string) error { return nil }, Minimize: noop, Restore: noop, Maximize: noop, Fullscreen: func(bool) error { return nil }}
	s.copyText = func(text string) bool { v.clipboard = text; return true }
	v.in = s.backendInput()
	return v, nil
}

// Draw consumes pending events, runs the callback once and returns an
// independent screenshot in physical pixels. No draw or timer runs implicitly.
func (v *Headless) Draw() (*image.RGBA, error) {
	if v.closed {
		return nil, fmt.Errorf("goi: headless window closed")
	}
	v.s.beginFrame(&v.r, v.size.X, v.size.Y, v.scale)
	closed, _, err := v.s.draw(&v.r, float32(v.width), float32(v.height), v.scale)
	v.closed = closed
	if err != nil {
		return nil, err
	}
	f := &v.r.commands.Frame
	software.Rasterize(f)
	img := *f.Pixels
	img.Pix = slices.Clone(img.Pix)
	return &img, nil
}

// Closed reports whether the callback requested a close or Close was called.
func (v *Headless) Closed() bool { return v.closed }

// Close releases the renderer and cached fonts. It is safe to call twice.
func (v *Headless) Close() {
	v.s.detachRouter()
	if v.s.cache != nil {
		v.s.cache.close()
	}
	*v = Headless{closed: true}
}

// Back sends a mobile or remote Back action. False means it reached the host.
func (v *Headless) Back() bool { return v.in.Back() }

// Advance moves the window clock forward without drawing.
func (v *Headless) Advance(d time.Duration) {
	if d < 0 {
		panic("goi: negative headless time step")
	}
	*v.s.clock = v.s.clock.Add(d)
}

// Move positions the pointer in logical window coordinates.
func (v *Headless) Move(x, y float32) { v.in.Motion(x, y) }

// Button presses or releases the primary pointer button at its current position.
func (v *Headless) Button(down bool) { v.in.Button(v.s.x, v.s.y, down) }

// Scroll sends a wheel event at the current pointer position.
func (v *Headless) Scroll(dx, dy float32) { v.in.Scroll(dx, dy) }

// Click clicks the center of the visible part of a control from the last
// draw. For nested scopes, list the keys from outermost to innermost.
func (v *Headless) Click(id string, scope ...string) error {
	var u UI
	for _, key := range scope {
		u.scope += scopeKey(key)
	}
	key := u.widgetID(id)
	for _, t := range v.s.targets {
		if t.id != key {
			continue
		}
		b := intersectRect(t.box, Rect{W: float32(v.width), H: float32(v.height)})
		x, y := b.X+b.W/2, b.Y+b.H/2
		if b.W <= 0 || b.H <= 0 || v.s.popup != nil || v.s.hit(x, y) != key {
			break
		}
		v.Move(x, y)
		v.Button(true)
		v.Button(false)
		return nil
	}
	return fmt.Errorf("goi: no clickable target %q in scopes %q", id, scope)
}

// Text commits text without synthesizing shortcuts.
func (v *Headless) Text(text string) { v.in.Text(text) }

// Press sends one key press and release. Pass the logical character (with
// its intended case) or a Key constant. Clipboard shortcuts use private text.
func (v *Headless) Press(ch rune, mods Modifiers) {
	in := &v.in
	k := headlessKeys[ch]
	in.Command(ch, mods, false)
	in.Track(uint32(ch), ch, k, true, false)
	defer in.SetMods(0)
	defer in.Track(uint32(ch), ch, k, false, false)
	if in.NavigateKey(k, mods, false) || in.EditMotion(k, mods) {
		return
	}
	if mods&(ModCtrl|ModSuper) != 0 {
		if backend.EditChord(mods, false) {
			switch unicode.ToUpper(ch) {
			case 'A':
				in.Key(keySelectAll, false)
			case 'C':
				in.Key(keyCopy, false)
			case 'X':
				in.Key(keyCut, false)
			case 'V':
				in.Paste(func() (string, error) { return v.clipboard, nil })
			}
		}
		return
	}
	switch ch {
	case KeyTab:
		in.Tab(mods.Shift(), float32(v.height))
	case KeyEscape:
		in.Escape()
	default:
		if k != keyNone {
			in.Key(k, mods.Shift())
		}
		if unicode.IsPrint(ch) {
			in.Text(string(ch))
		}
	}
}

var headlessKeys = map[rune]key{
	KeySpace: keySpace, KeyEnter: keyEnter, KeyLeft: keyLeft, KeyRight: keyRight,
	KeyUp: keyUp, KeyDown: keyDown, KeyHome: keyHome, KeyEnd: keyEnd,
	KeyBackspace: keyBackspace, KeyDelete: keyDelete,
}
