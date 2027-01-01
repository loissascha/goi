package goi

import (
	"fmt"
	"image"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/loissascha/goi/desktop"
	"github.com/loissascha/goi/internal/a11y"
	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/platform"
)

// Backend identifies the compiled backend. On Linux the default is "goilinux";
// use WindowState.Backend to identify the active Wayland or X11 connection.
const Backend = platform.Backend

// Options configures one window. Zero values select defaults.
type Options struct {
	Router              *Router // optional, one per window
	Title               string
	AppID               string      // Wayland desktop entry ID, X11 class or Win32 AppUserModelID
	Icon                image.Image // optional square runtime icon (1–1024 px), where supported
	Width, Height       int
	MinWidth, MinHeight int // logical pixels; zero leaves that dimension unconstrained
	MaxWidth, MaxHeight int
	FixedSize           bool // disable user resizing at the initial windowed size
	Maximized           bool
	Fullscreen          bool
	Decorations         DecorationMode           // Goi Linux, Cocoa and Win32: automatic by default
	TitleBar            *TitleBarStyle           // appearance of Goi-drawn decorations
	Theme               *Theme                   // nil selects the system theme when the window opens
	Scale               float32                  // multiplier for the OS display scale
	PinchZoom           bool                     // enable app-wide pinch zoom on Android and iOS; web always enables it
	Font                []byte                   // optional TrueType/OpenType font
	Renderer            string                   // "auto" prefers acceleration with software fallback. Empty keeps the backend default.
	FrameInterval       time.Duration            // Goi Linux, Cocoa and Win32: minimum time between frame starts
	IdleInterval        time.Duration            // longer interval after unchanged frames; see backend defaults
	OnDemand            bool                     // Stop periodic draws when idle. Schedule animations with RequestRedrawAt.
	ScreenReader        bool                     // Opt in to the platform accessibility bridge. See docs/accessibility.md.
	Library             string                   // SDL3 library path (only with -tags sdl3)
	OnClose             func(*Renderer)          // release resources before renderer destruction
	OnCloseRequest      func() bool              // return false to keep the window open; see UI.ConfirmClose
	OnDrop              func([]string)           // Goi Linux, Cocoa and Win32: receive local file drops before the frame
	OnDropDocuments     func([]desktop.Document) // Dropped files on web or desktop; read contents on a worker.
}

type windowState struct {
	router       *Router
	visit        *routeEntry
	measurements []float32
	hideCursor   bool
	reader       *screenReader
	layoutScroll float32
	spareTargets []target
	seenIDs      map[string]bool
	onDemand     bool
	redraw       *redrawState
	input
	allowClose     func() bool
	deferredQuit   bool
	app            *App
	window         WindowState
	driver         windowDriver
	theme          Theme
	cache          *textCache
	frame          func(*UI)
	scroll, limit  float32
	wheelMotion    wheelMotion
	hoverID        string
	hoverX, hoverY float32
	hoverSince     time.Time
	toast          string
	toastOptions   ToastOptions
	toastTheme     Theme
	lastFocus      string
	toastUntil     time.Time
}

func (o *Options) configureWindow() error {
	if o.Width <= 0 {
		o.Width = 720
	}
	if o.Height <= 0 {
		o.Height = 520
	}
	if o.Title == "" {
		o.Title = "Goi"
	}
	if !validTitle(o.Title) {
		return fmt.Errorf("goi: invalid window title")
	}
	for _, n := range []int{o.Width, o.Height, o.MinWidth, o.MinHeight, o.MaxWidth, o.MaxHeight} {
		if n < 0 || n > math.MaxInt32 {
			return fmt.Errorf("goi: invalid window dimension %d", n)
		}
	}
	if o.MaxWidth != 0 && o.MinWidth > o.MaxWidth || o.MaxHeight != 0 && o.MinHeight > o.MaxHeight {
		return fmt.Errorf("goi: minimum window size exceeds maximum")
	}
	if o.FixedSize && o.Maximized || o.Fullscreen && o.Maximized {
		return fmt.Errorf("goi: maximized startup conflicts with fixed size or fullscreen")
	}
	o.Width = max(o.Width, o.MinWidth)
	o.Height = max(o.Height, o.MinHeight)
	if o.MaxWidth > 0 {
		o.Width = min(o.Width, o.MaxWidth)
	}
	if o.MaxHeight > 0 {
		o.Height = min(o.Height, o.MaxHeight)
	}
	if o.FixedSize {
		o.MinWidth, o.MaxWidth = o.Width, o.Width
		o.MinHeight, o.MaxHeight = o.Height, o.Height
	}
	return nil
}

func validTitle(title string) bool { return utf8.ValidString(title) && !strings.ContainsRune(title, 0) }

// Run opens a native window. Call from main, one Run at a time.
func Run(o Options, frame func(*UI)) error {
	return runWindow(o, frame, nil)
}

func runWindow(o Options, frame func(*UI), app *App) error {
	if fn := o.OnDropDocuments; fn != nil && Backend != "goiweb" {
		paths := o.OnDrop
		o.OnDrop = func(names []string) {
			docs := make([]desktop.Document, len(names))
			for i, name := range names {
				docs[i] = desktop.LocalDocument(name)
			}
			fn(docs)
			if paths != nil {
				paths(names)
			}
		}
	}
	if err := o.configureWindow(); err != nil {
		return err
	}
	if o.Scale <= 0 {
		o.Scale = 1
	}
	theme := Dark()
	if o.Theme != nil {
		theme = *o.Theme
	} else if !PrefersDark() {
		theme = Light()
	}
	if o.Theme == nil && prefersTouch() {
		theme = TouchTheme(theme)
	}
	if theme.Height <= 0 || theme.FontSize <= 0 || theme.Gap < 0 || theme.Padding < 0 {
		return fmt.Errorf("invalid theme dimensions")
	}
	cache, err := newTextCache(o.Font)
	if err != nil {
		return err
	}
	s := &windowState{app: app, theme: theme, cache: cache, frame: frame, window: WindowState{Title: o.Title, Resizable: !o.FixedSize}}
	s.onDemand = o.OnDemand
	s.redraw = &redrawState{app: app}
	if app == nil {
		s.redraw.app = NewApp(AppOptions{})
		defer s.redraw.app.cancel()
	}
	defer s.redraw.stop()
	if err := s.attachRouter(o.Router, false); err != nil {
		cache.close()
		return err
	}
	defer s.detachRouter()
	if o.ScreenReader {
		r := &screenReader{wake: Waker{s.redraw}}
		if r.bridge = a11y.Open(r.request); r.bridge != nil {
			s.reader = r
			defer r.close()
		}
	}
	return run(o, s)
}

func (s *windowState) scrollBy(dy float32) {
	s.wheelMotion.move(&s.scroll, s.limit, dy, nil)
}

func (s *windowState) tab(reverse bool, height float32) {
	if s.documentCycle() != "" {
		return
	}
	if s.popup == nil && s.mods&^ModShift == 0 {
		for _, t := range s.targets {
			if t.id == s.focus && t.indent {
				s.send(t.id, action{indent: true, shift: reverse})
				return
			}
		}
	}
	s.input.tab(reverse)
	s.revealFocus(height)
}

func revealParents(b Rect, parent *viewport) (Rect, bool) {
	moved := false
	for v := parent; v != nil; v = v.parent {
		if x := v.xAxis; x != nil {
			x.reveal(b.X-x.box.X+x.start, b.W)
			b.X += x.start - x.offset
			moved = moved || x.start != x.offset
		}
		if !v.autoHeight {
			v.reveal(b.Y-v.box.Y+v.start, b.H)
			b.Y += v.start - v.offset
			moved = moved || v.start != v.offset
		}
		b = intersectRect(v.box, b)
	}
	return b, moved
}

func (s *windowState) revealFocus(height float32) {
	s.gridFocus, s.gridFocusAutomatic = "", false
	for _, t := range s.targets {
		if t.id != s.focus {
			continue
		}
		if t.collection != nil && t.collection.grid {
			// The last frame only knows visible cells. Resolve the item
			// before processing queued directions in the next grid layout.
			s.gridFocus = t.id
			return
		}
		b := t.box
		if t.parent != nil {
			b, _ = revealParents(t.full, t.parent)
		}
		if s.modalID != "" || s.panel != nil {
			return
		}
		// With the mobile keyboard open, the entire editor may not fit.
		// Scrolling to its bottom would hide a caret on the first line.
		if s.wantHandles && t.multiline && t.id == s.editor && b.H > height && s.textCaret.H > 0 {
			b = s.textCaret
		}
		// Several Tab events can arrive before layout updates the geometry.
		b.Y += s.layoutScroll - s.scroll
		if b.Y < 0 {
			s.scrollBy(b.Y)
		} else if bottom := b.Y + b.H; bottom > height {
			s.scrollBy(bottom - height)
		}
		break
	}
}

func (s *windowState) paste(read func() (string, error)) {
	if s.editing() {
		if text, err := read(); err == nil {
			s.send(s.focus, action{text: text, paste: true})
		}
	}
}

func (s *windowState) editing() bool {
	for _, t := range s.targets {
		if t.id == s.focus && t.edit {
			return true
		}
	}
	return false
}

func (s *windowState) draw(r *Renderer, width, height, scale float32) (closed, editing bool, err error) {
	// Include deferred modal and popover callbacks in the same critical section.
	if s.app != nil && s.app.group != nil {
		s.app.group.callbacks.Lock()
		defer s.app.group.callbacks.Unlock()
	}
	if s.router != nil {
		s.beginRoute()
	}
	t := s.theme
	s.hideCursor = false
	if s.wheelMotion.active() {
		s.wheelMotion.advance(&s.scroll, s.now())
		if s.wheelMotion.active() {
			Waker{s.redraw}.RequestRedraw()
		}
	}
	s.layoutScroll = s.scroll
	s.textCaret = Rect{}
	s.handles = backend.TextHandles{}
	s.imePreview = backend.EditorText{}
	if err = s.cache.resize(t.FontSize * scale); err != nil {
		return
	}
	if s.seenIDs == nil {
		s.seenIDs = make(map[string]bool)
	} else {
		clear(s.seenIDs)
	}
	u := UI{Theme: t, Width: width, Height: height, input: &s.input, bottom: height - t.Padding - s.scroll,
		x: t.Padding, y: t.Padding - s.scroll, w: max(0, width-2*t.Padding),
		frameState: &frameState{window: s, windowWidth: width, r: r, font: s.cache, scale: scale, seen: s.seenIDs, targets: s.spareTargets}}
	if s.reader != nil {
		u.semantics = s.reader.begin()
	}
	c := t.Background
	u.check(r.SetDrawColor(c.R, c.G, c.B, c.A))
	u.check(r.Clear())
	s.clearSurface(r)
	s.frame(&u)
	u.finishColumns()
	if u.dockPreview != nil {
		u.dockPreview()
	}
	previousModal := s.modalID
	if u.modal != nil {
		u.modal(&u)
	}
	s.dismissEscape, s.dismissOutside = false, false
	if previousModal != "" && u.modal == nil {
		s.resetKeyboard()
		s.modalID = ""
		s.focus = s.restoreFocus
		s.cancelDrag()
		s.popup = nil
	}
	if s.palette != nil && s.palette.id != s.modalID {
		s.palette = nil
	}
	if p := s.panel; p != nil {
		if u.drawPanel != nil && p.modal == s.modalID {
			u.drawPanel()
			u.tipID = ""
		} else {
			s.panel = nil
			s.cancelDrag()
		}
	}
	for id := range s.pickers {
		if !u.seen[id] {
			delete(s.pickers, id)
		}
	}
	s.views = u.views
	// Input and document strips consult the last frame during layout. Only
	// recycle its storage after all deferred controls have consumed it.
	clear(s.targets)
	s.spareTargets = s.targets[:0]
	if cap(s.spareTargets) > max(256, 4*len(u.targets)) {
		s.spareTargets = nil
	}
	if len(u.seen) > 4096 {
		s.seenIDs = nil
	}
	s.targets = u.targets
	automaticFocus := s.remoteFocus && !u.seen[s.focus]
	if automaticFocus {
		s.focus = nextTabStop(s.targets, "", false)
		u.focusRequest = s.focus
	}
	u.drawFocusRing()
	if u.inspector != nil {
		u.drawInspector()
	}
	if d := s.itemDrag; d != nil {
		if s.collectionAt(d.owner) == nil || s.capture != d.owner {
			s.cancelDrag()
		} else if d.active {
			u.dragPreview(d)
		}
	}
	if s.toast != "" {
		u.drawToast(u.Now())
	}
	if s.popup != nil && s.focus == s.popup.owner && len(u.menuItems) > 0 {
		u.drawPopup()
		s.hoverID = ""
		if u.presentTip != nil {
			u.presentTip(TooltipInfo{})
		}
	} else {
		s.popup = nil
		u.drawTooltip()
	}
	s.cache.endImages()
	s.cache.endSizes()
	u.ended = true
	s.measurements = s.measurements[:u.measurements]
	// A compositor can allow several input updates before one draw (Wayland).
	// Consume queued actions only after widgets have seen them, exactly once.
	clear(s.actions)
	s.gridFocus, s.gridFocusAutomatic = "", false
	s.keyEvents = s.keyEvents[:0]
	s.finishPointers(u.seen)
	s.shortcuts = s.shortcuts[:0]
	s.bindings, s.nextBindings = s.nextBindings, s.bindings
	clear(s.nextBindings)
	for id := range s.histories {
		if !u.seen[id] {
			delete(s.histories, id)
		}
	}
	for id := range s.numbers {
		if !u.seen[id] {
			delete(s.numbers, id)
		}
	}
	for id := range s.grids {
		if !u.seen[id] {
			delete(s.grids, id)
		}
	}
	if !u.seen[s.sliderID] {
		s.sliderID = ""
	}
	if !u.seen[s.numberDrag.id] {
		s.numberDrag = numberDrag{}
	}
	for id := range s.rangeUpper {
		if !u.seen[id] {
			delete(s.rangeUpper, id)
		}
	}
	for id := range s.hexDrafts {
		if !u.seen[id] || s.focus != id {
			delete(s.hexDrafts, id)
		}
	}
	for id := range s.dateDrafts {
		if !u.seen[id] || s.focus != id {
			delete(s.dateDrafts, id)
		}
	}
	s.limit = max(0, u.y+s.scroll+t.Padding-t.Gap-height)
	s.wheelMotion.clamp(&s.scroll, s.limit)
	if s.scroll != s.layoutScroll {
		Waker{s.redraw}.RequestRedraw()
	}
	if !u.seen[s.focus] {
		s.focus = ""
	}
	if s.focus != "" || !u.seen[s.tabResume] {
		s.tabResume = ""
	}
	if !u.seen[s.capture] {
		s.capture = ""
	}
	if !u.seen[s.scrollDrag] {
		s.scrollDrag = ""
	}
	if u.focusRequest != "" && s.focus == u.focusRequest {
		s.revealFocus(height)
		if s.gridFocus != "" {
			// Focus was assigned during layout, possibly after the grid.
			s.gridFocusAutomatic = automaticFocus
			Waker{s.redraw}.RequestRedraw()
		}
	}
	for _, v := range s.views {
		if v.focusReveal && v.id != s.focus {
			v.clearGridReveal()
			continue
		}
		if v.revealH <= 0 {
			continue
		}
		row := Rect{X: v.box.X, Y: v.box.Y + v.revealY, W: v.box.W, H: v.revealH}
		b, moved := revealParents(row, v.parent)
		if s.modalID == "" && s.panel == nil {
			s.scroll = min(s.limit, max(0, s.layoutScroll+min(b.Y, max(0, b.Y+b.H-height))))
			s.wheelMotion = wheelMotion{}
		}
		if moved || s.scroll != s.layoutScroll {
			Waker{s.redraw}.RequestRedraw()
		} else {
			// List views retain their selection across frames.
			if v.grid != nil || s.collectionAt(v.id) != nil {
				v.clearGridReveal()
			}
		}
	}
	s.lastFocus = s.focus
	adjustable := false
	for _, target := range s.targets {
		if target.id == s.focus {
			editing = target.edit
			adjustable = target.remoteAdjust
			break
		}
	}
	if edit := s.remoteSlider; edit != nil && (!adjustable || s.focus != edit.id) {
		s.remoteSlider = nil
	}
	if !editing || s.preeditID != s.focus {
		s.clearComposition()
	}
	if editing || s.popup != nil {
		s.resetKeyboard()
	}
	if s.reader != nil && u.err == nil && !u.closed {
		s.reader.publish(s, u.semantics)
	}
	return u.closed && (u.confirmed || s.allowClose == nil || s.allowClose()), editing, u.err
}

func (s *windowState) requestClose() bool {
	if s.app != nil && s.app.group != nil {
		s.app.group.callbacks.Lock()
		defer s.app.group.callbacks.Unlock()
	}
	return s.allowClose == nil || s.allowClose()
}

// ConfirmClose accepts a previously vetoed request without asking again.
// Call after a successful save or explicit discard. A deferred application
// quit also stops a tray app. Use CancelClose when dismissing the prompt.
func (u *UI) ConfirmClose() {
	if !u.valid() {
		return
	}
	u.closed, u.confirmed = true, true
	if s := u.window; s != nil && s.deferredQuit && s.app != nil {
		s.app.cancel()
	}
}

// CancelClose forgets a vetoed quit; the window stays open.
func (u *UI) CancelClose() {
	if u.valid() && u.window != nil {
		u.window.deferredQuit = false
	}
}
