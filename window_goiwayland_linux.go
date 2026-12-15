//go:build goiwayland && !sdl3

package goi

import (
	"fmt"
	"image"
	"math"
	"unicode"

	"github.com/loissascha/goi/internal/fileuri"
	"github.com/loissascha/goi/internal/gles"
	"github.com/loissascha/goi/internal/window"
)

const Backend = "goiwayland"

type renderBackend struct {
	history frameHistory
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
		if r.atlas.img != nil && o.OnClose != nil {
			o.OnClose(r)
		}
	}()
	opts := window.Options{Title: o.Title, AppID: o.AppID, Icon: o.Icon, Width: o.Width, Height: o.Height,
		FileDrops:     o.OnDrop != nil,
		FrameInterval: o.FrameInterval, IdleInterval: o.IdleInterval,
		MinWidth: o.MinWidth, MinHeight: o.MinHeight, MaxWidth: o.MaxWidth, MaxHeight: o.MaxHeight,
		ForceClient: o.Decorations == DecorationsClient, BarHeight: barHeight,
		Maximized: o.Maximized, Fullscreen: o.Fullscreen}
	if s.app != nil {
		opts.SetWake, opts.Dispatch = s.app.setWake, s.app.dispatch
	}
	err = window.Run(opts, func(f window.Frame) (*image.RGBA, bool, error) {
		if s.driver.title == nil {
			s.driver = windowDriver{title: f.Window.SetTitle, minimize: f.Window.Minimize, maximize: f.Window.Maximize, restore: f.Window.Restore, fullscreen: f.Window.SetFullscreen}
		}
		s.window.Maximized, s.window.Fullscreen, s.window.Focused = f.State.Maximized, f.State.Fullscreen, f.State.Focused
		s.window.ClientDecorated = f.BarHeight > 0
		s.window.DesktopParent = f.DesktopParent
		s.copyText = f.Copy
		scale := float32(f.Scale) * o.Scale
		width, height := float32(f.Width)/o.Scale, float32(f.Height-f.BarHeight)/o.Scale
		bar.layout(width, float32(f.BarHeight)/o.Scale, s.window)
		for _, e := range f.Events {
			if e.Kind == window.Drop {
				if paths := fileuri.List(e.Text); len(paths) > 0 && o.OnDrop != nil {
					o.OnDrop(paths)
				}
				continue
			}
			handled, close, err := bar.input(e, f, s, o.Scale)
			if err != nil || close {
				return nil, close, err
			}
			if handled {
				continue
			}
			if e.Kind == window.Motion {
				e.Y -= float32(f.BarHeight)
			}
			if e.Kind == window.Key && e.Ctrl && (e.Sym == 'v' || e.Sym == 'V') && s.editing() {
				f.Paste(s.focus)
			} else {
				s.waylandEvent(e, o.Scale, height)
			}
		}
		if r.atlas.img == nil || s.cache.size != max(1, int(math.Round(float64(s.theme.FontSize*scale)))) {
			r.atlas.reset()
		}
		r.begin(f.Width*f.Scale, (f.Height-f.BarHeight)*f.Scale, scale)
		closed, _, err := s.draw(r, width, height, scale)
		if err == nil && !closed {
			f.SetCursor(bar.cursor(s))
			if err := bar.paint(r, s, f.BarHeight*f.Scale); err != nil {
				return nil, false, err
			}
			if r.gpu != nil {
				dirty, err := r.renderGLES()
				if err != nil {
					return nil, false, err
				}
				f.Damage(dirty)
			} else {
				f.Damage(r.history.render(r))
			}
		}
		return r.pixels, closed, err
	})
	if err != nil {
		return fmt.Errorf("goi: goiwayland: %w", err)
	}
	return nil
}

func (s *windowState) waylandCursor() window.Cursor {
	id := s.capture
	if id == "" {
		id = s.hit(s.x, s.y)
	}
	for _, t := range s.targets {
		if t.id == id {
			if t.edit {
				return window.Text
			}
			if t.slider {
				return window.ResizeHorizontal
			}
			return window.Pointer
		}
	}
	return window.Default
}

func (s *windowState) waylandEvent(e window.Event, zoom, height float32) {
	switch e.Kind {
	case window.Motion:
		s.motion(e.X/zoom, e.Y/zoom)
	case window.Press, window.Release:
		s.button(s.x, s.y, e.Kind == window.Press)
	case window.RightPress:
		s.contextClick(s.x, s.y)
	case window.Scroll:
		s.wheel(e.Y/zoom + e.Lines*s.theme.Height)
	case window.Paste:
		if s.focus == e.Target && s.editing() {
			s.send(s.focus, action{text: e.Text})
		}
	case window.Leave:
		s.x, s.y = -1, -1
		s.cancelDrag()
	case window.Blur:
		s.focus = ""
		s.cancelDrag()
	case window.Key:
		if e.Ctrl {
			switch e.Sym {
			case 'a', 'A':
				s.send(s.focus, action{key: keySelectAll})
			case 'c', 'C':
				s.send(s.focus, action{key: keyCopy})
			case 'x', 'X':
				s.send(s.focus, action{key: keyCut})
			}
			return
		}
		switch e.Sym {
		case 0xff09, 0xfe20: // Tab, ISO_Left_Tab
			s.tab(e.Sym == 0xfe20, height)
		case 0xff1b:
			s.escape()
		default:
			if k := waylandKeys[e.Sym]; k != keyNone && !(e.Repeat && k == keySpace) {
				s.send(s.focus, action{key: k, shift: e.Shift})
			}
			if unicode.IsPrint(e.Rune) {
				s.send(s.focus, action{text: string(e.Rune)})
			}
		}
	}
}

// XKB keysyms independent of the physical keyboard layout.
var waylandKeys = map[uint32]key{
	0xff52: keyUp, 0xff54: keyDown,
	0xff0d: keyEnter, 0xff8d: keyEnter, 0x20: keySpace, 0xff08: keyBackspace,
	0xffff: keyDelete, 0xff51: keyLeft, 0xff53: keyRight, 0xff50: keyHome, 0xff57: keyEnd,
}
