//go:build !sdl3

package goi

import (
	"fmt"
	"math"

	"github.com/loissascha/goi/internal/platform"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/titlebar"
)

type Rect struct{ X, Y, W, H float32 }

type clipRect struct{ X, Y, W, H int32 }

type Point struct{ X, Y float32 }

type FloatColor struct{ R, G, B, A float32 }

type Vertex struct {
	Position Point
	Color    FloatColor
	TexCoord Point
}

type renderBackend = platform.Graphics

// Vulkan exposes borrowed native handles when the selected API is Vulkan.
func Vulkan(r *Renderer) (VulkanContext, bool) {
	if r == nil {
		return VulkanContext{}, false
	}
	ctx, ok := platform.Vulkan(&r.renderBackend)
	return VulkanContext(ctx), ok
}

func run(o Options, s *windowState) error {
	defer s.cache.close()
	r := &Renderer{}
	w := platform.Window{
		Config: s.backendConfig(o), App: s.app.platformApp(), AppID: o.AppID,
		FrameInterval: o.FrameInterval, IdleInterval: o.IdleInterval, OnDrop: o.OnDrop,
		Graphics: &r.renderBackend, Frame: &r.commands.Frame,
		Draw: func(w, h int, width, height, scale float32) (bool, error) {
			s.beginFrame(r, w, h, scale)
			closed, _, err := s.draw(r, width, height, scale)
			return closed, err
		},
		Close: func() {
			if o.OnClose != nil {
				o.OnClose(r)
			}
		},
	}
	if platform.ClientBars {
		bar, h, err := newTitleBar(o, s.theme)
		if err != nil {
			return err
		}
		w.ClientDecorations = o.Decorations == DecorationsClient
		w.Bar, w.BarHeight = &bar.Bar, h
		w.PaintBar = func(top int) error { return bar.paint(r, s, top) }
		w.DecorationState = func(parent string, client bool) { s.window.DesktopParent, s.window.ClientDecorated = parent, client }
		w.Captured = func() bool { return s.capture != "" }
		w.Editor = func() (bool, bool) {
			return s.focus != "" && s.focus == s.editor, s.selection.anchor != s.selection.cursor
		}
		w.PasteTarget = func() string {
			if s.editing() {
				return s.focus
			}
			return ""
		}
		w.Cursor = s.cursor
		w.Target = func(i int) (platform.Target, bool) {
			if i >= len(s.targets) {
				return platform.Target{}, false
			}
			t := s.targets[i]
			return platform.Target{Box: titlebar.Rect(t.box), Cursor: t.cursor()}, true
		}
	}
	return platform.Run(&w)
}

func (t target) cursor() platform.Cursor {
	if t.edit {
		return platform.Text
	}
	if t.slider {
		return platform.ResizeHorizontal
	}
	return platform.Pointer
}

func (s *windowState) cursor() platform.Cursor {
	id := s.capture
	if id == "" {
		id = s.hit(s.x, s.y)
	}
	for _, t := range s.targets {
		if t.id == id {
			return t.cursor()
		}
	}
	return platform.Default
}

// Renderer collects triangles for the current frame. The GPU and software
// paths consume the same clipped batches in declaration order. The default
// GoGPU build also exposes Device() for borrowing the window's wgpu device.
type Renderer struct {
	renderBackend
	commands render.Encoder
}

// Name reports the active renderer.
func (r *Renderer) Name() (string, error) { return r.renderBackend.Name() }

// A change in the rasterized font size invalidates all cached glyph UVs.
func (s *windowState) beginFrame(r *Renderer, w, h int, scale float32) {
	if r.commands.Frame.Atlas == nil || s.cache.size != max(1, int(math.Round(float64(s.theme.FontSize*scale)))) {
		r.commands.ResetAtlas()
	}
	r.commands.Begin(w, h, scale)
}

func (r *Renderer) SetClipRect(b *clipRect) error {
	return r.commands.SetClipRect((*render.ClipRect)(b))
}

func (r *Renderer) SetDrawColor(red, green, blue, alpha uint8) error {
	return r.commands.SetDrawColor(red, green, blue, alpha)
}

func (r *Renderer) Clear() error { return r.commands.Clear() }

func (r *Renderer) RenderFillRect(b *Rect) error { return r.commands.RenderFillRect((*render.Rect)(b)) }

// RenderGeometry draws colored triangles, optionally indexed. Pass nil for texture.
func (r *Renderer) RenderGeometry(texture *Texture, v []Vertex, indices []int32) error {
	if texture != nil {
		return fmt.Errorf("goi: native RenderGeometry expects untextured triangles")
	}
	return r.commands.Geometry(len(v), indices, func(i int) render.Vertex {
		vertex := v[i]
		return render.Vertex{Position: render.Point(vertex.Position), Color: render.FloatColor(vertex.Color)}
	})
}

type Texture struct {
	uv   Rect
	tint FloatColor
}

func (t *Texture) Destroy() {}

func (t *Texture) SetColorMod(r, g, b uint8) error {
	t.tint.R, t.tint.G, t.tint.B = float32(r)/255, float32(g)/255, float32(b)/255
	return nil
}

func (t *Texture) SetAlphaMod(a uint8) error { t.tint.A = float32(a) / 255; return nil }

func newGlyphTexture(r *Renderer, w, h int, pixels []byte) (*Texture, error) {
	uv, err := r.commands.Glyph(w, h, pixels)
	if err != nil {
		return nil, err
	}
	return &Texture{uv: Rect(uv)}, nil
}

func (r *Renderer) RenderTexture(t *Texture, _ *Rect, b *Rect) error {
	return r.commands.DrawGlyph(render.Rect(t.uv), render.FloatColor(t.tint), render.Rect(*b))
}
