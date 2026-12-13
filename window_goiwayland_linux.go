//go:build goiwayland && !sdl3

package goi

import (
	"fmt"
	"image"
	"math"
	"unicode"

	"github.com/loissascha/goi/internal/window"
)

const Backend = "goiwayland"

type renderBackend struct{}

func (*Renderer) Name() (string, error)      { return "software", nil }
func Vulkan(*Renderer) (VulkanContext, bool) { return VulkanContext{}, false }

func run(o Options, s *windowState) error {
	defer s.cache.close()
	if o.Renderer != "" && o.Renderer != "software" {
		return fmt.Errorf("goi: goiwayland supports only software rendering, got %q", o.Renderer)
	}
	r := &Renderer{}
	defer func() {
		if r.atlas.img != nil && o.OnClose != nil {
			o.OnClose(r)
		}
	}()
	opts := window.Options{Title: o.Title, AppID: o.AppID, Icon: o.Icon, Width: o.Width, Height: o.Height}
	err := window.Run(opts, func(f window.Frame) (*image.RGBA, bool, error) {
		scale := float32(f.Scale) * o.Scale
		height := float32(f.Height) / o.Scale
		for _, e := range f.Events {
			s.waylandEvent(e, o.Scale, height)
		}
		if r.atlas.img == nil || s.cache.size != max(1, int(math.Round(float64(s.theme.FontSize*scale)))) {
			r.atlas.reset()
		}
		r.begin(f.Width*f.Scale, f.Height*f.Scale, scale)
		closed, _, err := s.draw(r, float32(f.Width)/o.Scale, height, scale)
		if err == nil && !closed {
			r.rasterize()
		}
		return r.pixels, closed, err
	})
	if err != nil {
		return fmt.Errorf("goi: goiwayland: %w", err)
	}
	return nil
}

func (s *windowState) waylandEvent(e window.Event, zoom, height float32) {
	switch e.Kind {
	case window.Motion:
		s.x, s.y = e.X/zoom, e.Y/zoom
		s.send(s.capture, action{drag: true, x: s.x})
	case window.Press, window.Release:
		s.button(s.x, s.y, e.Kind == window.Press)
	case window.Scroll:
		s.scrollBy(e.Y / zoom)
	case window.Leave:
		s.x, s.y = -1, -1
		s.capture = ""
	case window.Blur:
		s.focus, s.capture = "", ""
	case window.Key:
		switch e.Sym {
		case 0xff09, 0xfe20: // Tab, ISO_Left_Tab
			s.tab(e.Sym == 0xfe20, height)
		case 0xff1b:
			s.focus, s.capture = "", ""
		default:
			if k := waylandKeys[e.Sym]; k != keyNone {
				s.send(s.focus, action{key: k})
			}
			if unicode.IsPrint(e.Rune) {
				s.send(s.focus, action{text: string(e.Rune)})
			}
		}
	}
}

// XKB keysyms independent of the physical keyboard layout.
var waylandKeys = map[uint32]key{
	0xff0d: keyEnter, 0xff8d: keyEnter, 0x20: keySpace, 0xff08: keyBackspace,
	0xffff: keyDelete, 0xff51: keyLeft, 0xff53: keyRight, 0xff50: keyHome, 0xff57: keyEnd,
}
