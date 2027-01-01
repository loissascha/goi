//go:build !sdl3

package goi

import (
	"image"
	"math"

	"github.com/loissascha/goi/internal/platform"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/titlebar"
	"github.com/loissascha/goi/internal/webhost"
)

type Rect struct{ X, Y, W, H float32 }

const separateNearestTexture = false

func (u *UI) drawLinearGPU(src image.Image, dst, uv, visible Rect) (bool, error) {
	r := &u.r.commands
	if !r.Frame.LinearImages {
		return false, nil
	}
	size := src.Bounds().Size()
	if size.X > 2048 || size.Y > 2048 {
		src, dst, uv = visibleSource(src, dst, uv, visible)
		size = src.Bounds().Size()
		// At fit zoom the CPU preview may be much smaller than the source.
		if size.X > 8192 || size.Y > 8192-render.AtlasSize || size.X*size.Y > 16<<20 {
			return false, nil
		}
	}
	t, err := u.ImageTexture(src)
	if err != nil {
		return false, nil // try the smaller preview if the atlas is crowded
	}
	region := render.Rect{X: t.uv.X + uv.X*t.uv.W, Y: t.uv.Y + uv.Y*t.uv.H, W: uv.W * t.uv.W, H: uv.H * t.uv.H}
	return true, r.DrawLinearImage(t.bounds, region, render.Rect(dst))
}

// Use a single tile-aligned source window. A one-texel margin supplies
// both taps at each edge, and small pans reuse the same atlas placement.
func visibleSource(src image.Image, dst, uv, visible Rect) (image.Image, Rect, Rect) {
	const tile = 256
	axis := func(origin, span, start, length, lo, extent float32, n int) (int, int, float32, float32) {
		slope := float64(length) * float64(n) / float64(span)
		first := float64(start)*float64(n) + float64(lo-origin)*slope
		width := float64(extent) * slope
		l := max(0, (int(math.Floor(first))-1)/tile*tile)
		h := min(n, (int(math.Ceil(first+width))+tile)/tile*tile)
		return l, h, float32((first - float64(l)) / float64(h-l)), float32(width / float64(h-l))
	}
	b := src.Bounds()
	x0, x1, x, w := axis(dst.X, dst.W, uv.X, uv.W, visible.X, visible.W, b.Dx())
	y0, y1, y, h := axis(dst.Y, dst.H, uv.Y, uv.H, visible.Y, visible.H, b.Dy())
	if x1 <= x0 || y1 <= y0 {
		return src, dst, uv
	}
	region := image.Rect(x0, y0, x1, y1).Add(b.Min)
	if region == b {
		return src, dst, uv
	}
	part := imageRegion{Image: src, bounds: region}
	if d, ok := src.(*DynamicImage); ok {
		part.version = d.version
	}
	return part, visible, Rect{X: x, Y: y, W: w, H: h}
}

type clipRect struct{ X, Y, W, H int32 }

type Point struct{ X, Y float32 }

type FloatColor struct{ R, G, B, A float32 }

type Vertex struct {
	Position Point
	Color    FloatColor
	TexCoord Point
}

type renderBackend = platform.Graphics

// Vulkan returns false on Goi's native backends. SDL3 can expose Vulkan handles.
func Vulkan(*Renderer) (VulkanContext, bool) { return VulkanContext{}, false }

func run(o Options, s *windowState) error {
	if s.app != nil && s.app.group != nil {
		lock := &s.app.group.callbacks
		if drop := o.OnDrop; drop != nil {
			o.OnDrop = func(paths []string) {
				lock.Lock()
				defer lock.Unlock()
				drop(paths)
			}
		}
		if closeWindow := o.OnClose; closeWindow != nil {
			o.OnClose = func(r *Renderer) {
				lock.Lock()
				defer lock.Unlock()
				closeWindow(r)
			}
		}
	}
	defer s.cache.close()
	r := &Renderer{}
	w := platform.Window{
		OnDropDocuments: o.OnDropDocuments,
		OnDemand:        o.OnDemand,
		Config:          s.backendConfig(o), App: s.redraw.app.platformApp(), AppID: o.AppID,
		FrameInterval: o.FrameInterval, IdleInterval: o.IdleInterval, OnDrop: o.OnDrop,
		Graphics: &r.renderBackend, Frame: &r.commands.Frame,
		Draw: func(w, h int, width, height, scale float32) (bool, error) {
			if s.app != nil && s.app.surface != nil && o.Theme != nil {
				s.theme = *o.Theme
			}
			s.beginFrame(r, w, h, scale)
			closed, _, err := s.draw(r, width, height, scale)
			r.surfaces.Finish(false, s.modalID != "" || s.popup != nil || s.panel != nil)
			return closed, err
		},
		Close: func() {
			r.surfaces.Finish(true, false)
			if o.OnClose != nil {
				o.OnClose(r)
			}
		},
	}
	if s.app == nil && w.App != nil {
		w.App.Quit = nil
	}
	if s.app != nil && s.app.surface != nil {
		// Restore widget focus only after the compositor returns the seat.
		// Blur must still clear held keys, preedit and pointer capture.
		var saved string
		restore := func() {
			if s.window.Focused && saved != "" {
				if s.focus == "" {
					for _, t := range s.targets {
						if t.id == saved {
							s.focus = saved
							break
						}
					}
				}
				saved = ""
			}
		}
		state, blur := w.State, w.Input.Blur
		w.State = func(maximized, fullscreen, focused bool) { state(maximized, fullscreen, focused); restore() }
		w.Input.Blur = func() { saved = s.focus; blur(); restore() }
	}
	if platform.ClientBars {
		bar, h, err := newTitleBar(o, s.theme)
		if err != nil {
			return err
		}
		w.ClientDecorations = o.Decorations == DecorationsClient
		w.Bar, w.BarHeight = &bar.Bar, h
		if o.TitleBar == nil && (s.app == nil || s.app.surface == nil) {
			stop := bar.FollowButtons(Waker{s.redraw}.RequestRedraw)
			defer stop()
		}
		w.PaintBar = func(top int) error { return bar.paint(r, s, top) }
		w.DecorationState = func(parent string, client bool) { s.window.DesktopParent, s.window.ClientDecorated = parent, client }
		w.Captured = func() bool { return s.capture != "" || s.middle != "" || s.right != "" }
		w.Editor = func() (bool, bool) {
			return s.focus != "" && s.focus == s.editor, s.selection.anchor != s.selection.cursor
		}
		w.PasteTarget = func() string {
			if s.editing() {
				return s.focus
			}
			return ""
		}
		w.Cursor = func() platform.Cursor { return platform.Cursor(s.cursor()) }
		w.Target = func(i int) (platform.Target, bool) {
			if i >= len(s.targets) {
				return platform.Target{}, false
			}
			t := s.targets[i]
			return platform.Target{Box: titlebar.Rect(t.box), Cursor: platform.Cursor(t.cursor())}, true
		}
	}
	return platform.Run(&w)
}

// Renderer collects triangles for the current frame. The GPU and software
// paths consume the same clipped batches in declaration order.
type Renderer struct {
	renderBackend
	surfaces webhost.Registry
	commands render.Encoder
	headless bool
}

// TrackSurface registers a native child for the current layout, including
// fully clipped children whose canvas callbacks will not run.
func (u *UI) TrackSurface(s webhost.Surface) bool {
	r := u.r
	if r.headless {
		return false
	}
	if r.surfaces == nil {
		r.surfaces = make(webhost.Registry)
	}
	r.surfaces[s] = webhost.Clipped
	return true
}

// ShowSurface marks a registered child as visible in this frame.
func (r *Renderer) ShowSurface(s webhost.Surface) { r.surfaces[s] = webhost.Visible }

// Name reports the active renderer.
func (r *Renderer) Name() (string, error) {
	if r.headless {
		return "software", nil
	}
	return r.renderBackend.Name()
}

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

// Scrolling can place a canvas between logical pixels. Clip at device
// pixel centers so a fractional offset cannot trim its bottom/right edges.
func setCanvasClip(r *Renderer, b Rect) error {
	c := &r.commands
	edge := func(v float32) int { return int(math.Ceil(float64(v*c.Scale) - .5)) }
	c.Clip = c.Frame.Bounds.Intersect(image.Rect(edge(b.X), edge(b.Y), edge(b.X+b.W), edge(b.Y+b.H)))
	return nil
}

func (r *Renderer) SetDrawColor(red, green, blue, alpha uint8) error {
	return r.commands.SetDrawColor(red, green, blue, alpha)
}

func (r *Renderer) Clear() error { return r.commands.Clear() }

func (s *windowState) clearSurface(r *Renderer) {
	if s.app != nil && s.app.transparent {
		r.commands.ClearVideo(r.commands.Frame.Bounds)
	}
}

func (r *Renderer) RenderFillRect(b *Rect) error { return r.commands.RenderFillRect((*render.Rect)(b)) }

// RenderGeometry draws colored triangles, optionally indexed. Pass nil for
// solid colors or use ImageTexture with normalized texture coordinates.
func (r *Renderer) RenderGeometry(texture *Texture, v []Vertex, indices []int32) error {
	return r.commands.Geometry(len(v), indices, texture != nil, func(i int) render.Vertex {
		vertex := v[i]
		out := render.Vertex{Position: render.Point(vertex.Position), Color: render.FloatColor(vertex.Color)}
		if texture != nil {
			uv := texture.uv
			out.TexCoord = render.Point{X: uv.X + vertex.TexCoord.X*uv.W, Y: uv.Y + vertex.TexCoord.Y*uv.H}
		}
		return out
	})
}

type Texture struct {
	uv     Rect
	tint   FloatColor
	bounds image.Rectangle
}

func placeImage(r *Renderer, src image.Image, t *Texture, dirty image.Rectangle, _ bool) (*Texture, error) {
	if t == nil {
		t = &Texture{}
	}
	b, err := r.commands.PlaceImage(src, t.bounds, dirty)
	if err != nil {
		return nil, err
	}
	t.bounds = b
	t.uv = Rect{X: float32(b.Min.X) / render.AtlasSize, Y: float32(b.Min.Y) / render.AtlasSize, W: float32(b.Dx()) / render.AtlasSize, H: float32(b.Dy()) / render.AtlasSize}
	t.tint = FloatColor{R: 1, G: 1, B: 1, A: 1}
	return t, nil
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

func (r *Renderer) RenderTexture(t *Texture, src *Rect, b *Rect) error {
	if !t.bounds.Empty() {
		uv := t.uv
		if src != nil {
			uv.X += src.X / render.AtlasSize
			uv.Y += src.Y / render.AtlasSize
			uv.W, uv.H = src.W/render.AtlasSize, src.H/render.AtlasSize
		}
		return r.commands.DrawImage(render.Rect(uv), render.FloatColor(t.tint), render.Rect(*b))
	}
	return r.commands.DrawGlyph(render.Rect(t.uv), render.FloatColor(t.tint), render.Rect(*b))
}
