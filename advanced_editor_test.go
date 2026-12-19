//go:build !sdl3

package goi

import (
	"image"
	"strings"
	"testing"

	"github.com/loissascha/goi/internal/render/software"
	"golang.org/x/image/font/gofont/gomono"
)

func TestEditorSelectionSearchIndent(t *testing.T) {
	text := "écho\none\nécho"
	var ed TextEditor
	if !ed.Find(text, "é", false) || ed.SelectedText(text) != "é" || ed.Cursor != 2 {
		t.Fatal(ed)
	}
	if !ed.Find(text, "é", true) || ed.Anchor != 10 {
		t.Fatal(ed)
	}
	if !ed.Find(text, "é", false) || ed.Anchor != 0 || ed.Find(text, "missing", false) {
		t.Fatal(ed)
	}
	ed.Select(10, 0)
	o := TextAreaOptions{Editor: &ed, Indent: 2, LineNumbers: true, Spans: []TextSpan{{Start: 0, End: 6, Text: Color{G: 255, A: 255}}}}
	s, draw := widgetFrames(t, func(u *UI) {
		u.TextArea("body", "", &text, 122, o)
		u.Button("next", "Next")
	})
	s.focus = "body"
	s.tab(false, 300)
	draw()
	if text != "  écho\n  one\nécho" || ed.Anchor != 14 || ed.Cursor != 2 {
		t.Fatal(text, ed)
	}
	s.send("body", action{undo: true})
	draw()
	if text != "écho\none\nécho" || ed.Anchor != 10 || ed.Cursor != 0 {
		t.Fatal(text, ed)
	}
	s.send("body", action{redo: true})
	draw()
	s.tab(true, 300)
	draw()
	if text != "écho\none\nécho" || ed.Anchor != 10 || ed.Cursor != 0 {
		t.Fatal(text, ed)
	}
	o.MaxLength = 14
	s.tab(false, 300)
	draw()
	if text != "écho\none\nécho" {
		t.Fatal(text)
	}
	o.ReadOnly = true
	draw()
	s.tab(false, 300)
	draw()
	if s.focus != "next" {
		t.Fatal(s.focus)
	}
}

func TestAreaLayoutCacheAndReveal(t *testing.T) {
	text := strings.Repeat("here\n", 100000) + "target"
	var ed TextEditor
	o := TextAreaOptions{Editor: &ed, NoWrap: true, LineNumbers: true}
	s, draw := widgetFrames(t, func(u *UI) { u.TextArea("editor", "", &text, 128, o) })
	first := s.views[0].textLayout
	s.focus = "editor"
	draw()
	ed.Find(text, "target", false)
	draw()
	if v := s.views[0]; v.offset != v.limit || v.offset == 0 || v.textLayout != first || len(first.lines) != 100001 {
		t.Fatal("cache or reveal failed", v.offset, v.limit)
	}
	o.Style.FontSize = 22
	draw()
	if s.views[0].textLayout == first {
		t.Fatal("stale font metrics")
	}
	text = "é"
	ed.Select(1, 100)
	draw()
	if ed.Anchor != 0 || ed.Cursor != 2 || s.views[0].offset != 0 {
		t.Fatal(ed)
	}
}

func TestPreeditCommitAndCancel(t *testing.T) {
	text := "base"
	ed := TextEditor{Cursor: 4}
	s, draw := widgetFrames(t, func(u *UI) {
		u.TextField("edit", "", &text, TextFieldOptions{Editor: &ed})
		u.Button("done", "Done")
	})
	s.focus = "edit"
	draw()
	in := s.backendInput()
	in.Preedit("a漢é", 1, 1)
	draw()
	draw()
	if text != "base" || s.preedit != (Composition{"a漢é", 1, 4}) || !in.Composing() || s.textCaret.H == 0 {
		t.Fatal(text, s.preedit, s.textCaret)
	}
	in.Escape()
	draw()
	if text != "base" || in.Composing() || s.focus != "edit" {
		t.Fatal(text, s.focus)
	}
	in.Preedit("漢", -1, 0)
	in.Text("漢")
	draw()
	if text != "漢" || in.Composing() || ed.Cursor != 3 {
		t.Fatal(text, ed)
	}
	s.send("edit", action{undo: true})
	draw()
	if text != "base" {
		t.Fatal(text)
	}
	in.Preedit("test", 0, 2)
	s.tab(false, 300)
	draw()
	if in.Composing() || s.preedit.Text != "" {
		t.Fatal("stale draft")
	}
}

func TestImageViewerTransform(t *testing.T) {
	img := image.NewNRGBA(image.Rect(20, 30, 120, 80))
	ink := Color{R: 150, G: 20, A: 128}
	img.SetNRGBA(45, 55, ink)
	var view ImageView
	var result ImageViewResult
	s, draw := widgetFrames(t, func(u *UI) {
		result = u.ImageViewer("v", img, 180, &view, ImageViewerOptions{Overlay: func(v *UI, r ImageViewResult) error {
			if v.canvasClip != r.Viewport {
				t.Fatal("missing clip")
			}
			return nil
		}})
	})
	s.motion(111, 111)
	draw()
	if result.Pixel != image.Pt(45, 55) || !result.Inside || result.Color != ink {
		t.Fatal(result)
	}
	s.canvasScroll(0, -180)
	draw()
	if result.Pixel != image.Pt(45, 55) || view.Zoom != 7.2 {
		t.Fatal(result, view)
	}
	old := view.Pan
	s.button(111, 111, true)
	s.motion(135, 125)
	s.button(135, 125, false)
	draw()
	if view.Pan.X != old.X+24 || view.Pan.Y != old.Y+14 {
		t.Fatal(old, view)
	}
	s.send("v", action{key: keyEnter})
	draw()
	if view.Zoom != 1 || view.Pan != (Point{}) {
		t.Fatal(view)
	}
	s.send("v", action{key: keyHome})
	draw()
	if view != (ImageView{}) {
		t.Fatal(view)
	}
}

func TestLinearCanvasCache(t *testing.T) {
	pixels := image.NewNRGBA(image.Rect(4, 6, 8, 8))
	for y := 6; y < 8; y++ {
		for x := 4; x < 8; x++ {
			pixels.SetNRGBA(x, y, Color{R: uint8((x - 4) * 80), A: 255})
		}
	}
	img := NewDynamicImage(pixels)
	show := true
	s, draw := widgetFrames(t, func(u *UI) {
		if !show {
			return
		}
		u.Canvas(64, func(_ *Renderer, b Rect) error {
			b.W = 64
			if err := u.DrawImageLinear(img, b, ImageCover); err != nil {
				return err
			}
			b.X += 80
			return u.DrawImageLinear(img, b, ImageContain)
		})
	})
	previews := s.cache.previews
	if len(previews) != 2 || previews[0].pixels.Rect.Dy() != 64 || previews[1].pixels.Rect.Dy() != 32 {
		t.Fatal("fit or coverage")
	}
	a, b := previews[0].pixels.NRGBAAt(0, 0), previews[1].pixels.NRGBAAt(0, 0)
	if a.R < 35 || a.R > 45 || b.R != 0 {
		t.Fatal("cover crop", a, b)
	}
	v := previews[0].image.version
	draw()
	if s.cache.previews[0].image.version != v {
		t.Fatal("unchanged canvas preview rebuilt")
	}
	img.MarkDirty()
	draw()
	if s.cache.previews[0].image.version == v {
		t.Fatal("missed dynamic change")
	}
	show = false
	draw()
	if len(s.cache.previews) != 0 || len(s.cache.images) != 0 {
		t.Fatal("retained unused previews")
	}
}

func TestViewerSampling(t *testing.T) {
	img := image.NewNRGBA(image.Rect(12, 14, 14, 16))
	img.SetNRGBA(12, 14, Color{R: 255, A: 255})
	img.SetNRGBA(13, 15, Color{R: 255, A: 255})
	img.SetNRGBA(13, 14, Color{B: 255, A: 255})
	img.SetNRGBA(12, 15, Color{B: 255, A: 255})
	for _, scale := range []float32{1, 1.25, 2} {
		cache, err := newTextCache(nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(cache.close)
		s := &windowState{cache: cache, theme: Dark(), frame: func(u *UI) {
			v := u.Columns(2)
			v[0].ImageViewer("near", img, 80, &ImageView{})
			v[1].ImageViewer("smooth", img, 80, &ImageView{}, ImageViewerOptions{Smooth: true})
		}}
		r := &Renderer{}
		r.commands.ResetAtlas()
		r.commands.Begin(int(208*scale), int(120*scale), scale)
		if _, _, err := s.draw(r, 208, 120, scale); err != nil {
			t.Fatal(err)
		}
		software.Rasterize(&r.commands.Frame)
		at := func(x float32) Color {
			c := r.commands.Frame.Pixels.RGBAAt(int(x*scale), int(32*scale))
			return Color(c)
		}
		if a, b, c := at(59), at(147), at(112); a.R != 255 || a.B != 0 || b.R < 100 || b.B < 100 || c.R != 255 {
			t.Fatal(scale, a, b, c)
		}
	}
}

func TestSmoothViewerRefresh(t *testing.T) {
	pixels := image.NewNRGBA(image.Rect(3, 4, 5, 6))
	img := NewDynamicImage(pixels)
	var view ImageView
	show := true
	s, draw := widgetFrames(t, func(u *UI) {
		if show {
			u.ImageViewer("v", img, 120, &view, ImageViewerOptions{Smooth: true})
		}
	})
	p := s.customTarget("v").preview
	version := p.image.version
	draw()
	if s.customTarget("v").preview != p || p.image.version != version {
		t.Fatal("unchanged preview regenerated")
	}
	ink := Color{G: 255, A: 128}
	pixels.SetNRGBA(3, 4, ink)
	img.MarkDirty()
	draw()
	if p.image.version == version || p.pixels.NRGBAAt(3, 3) != ink {
		t.Fatal("stale preview", p.pixels.NRGBAAt(3, 3))
	}
	show = false
	draw()
	if s.customTarget("v") != nil || len(s.cache.images) != 0 {
		t.Fatal("hidden preview retained")
	}
}

func TestGradientStops(t *testing.T) {
	g := Gradient{{0, Color{R: 255, A: 255}}, {1, Color{B: 255, A: 255}}}
	j := 0
	var changed bool
	s, draw := widgetFrames(t, func(u *UI) { changed = u.GradientEditor("sky", &g, &j) })
	s.send("sky/add", action{click: true})
	draw()
	if !changed || len(g) != 3 || j != 1 || g[1].Color != (Color{R: 128, B: 128, A: 255}) {
		t.Fatal(g, j)
	}
	s.button(200, 62, true)
	s.motion(310, 62)
	draw()
	if !changed || g[1].Position <= .5 {
		t.Fatal(g)
	}
	s.escape()
	draw()
	if !changed || g[1].Position != .5 {
		t.Fatal(g)
	}
	s.send("sky", action{key: keyDelete})
	draw()
	if len(g) != 2 || !changed {
		t.Fatal(g)
	}
	s.send("sky", action{key: keyDelete})
	draw()
	if len(g) != 2 || changed {
		t.Fatal(g)
	}
}

func TestFontFallbackLayout(t *testing.T) {
	a, b := testFonts(t)
	stack := a.WithFallbacks(b)
	const text = "i♞😀W"
	for _, scale := range []float32{1, 1.25, 2} {
		cache, err := newTextCache(nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(cache.close)
		s := windowState{cache: cache, theme: Dark()}
		s.frame = func(u *UI) {
			theme := u.Theme
			measure := func(f *Typeface, line string) float32 {
				theme.Typeface = f
				var width float32
				u.WithTheme(theme, func(v *UI) { width = v.MeasureText(line).W })
				return width
			}
			i, knight, smile, w := measure(a, "i"), measure(b, "♞"), measure(b, "😀"), measure(a, "W")
			theme.Typeface = stack
			u.WithTheme(theme, func(v *UI) {
				if got, want := v.MeasureText(text).W, i+knight+smile+w; got < want-.01 || got > want+.01 {
					t.Fatal(scale, got, want)
				}
				for x, want := range map[float32]int{i + knight*.25: 1, i + knight*.75: 4, i + knight + smile*.75: 8} {
					if got := v.TextIndexAt(text, x); got != want {
						t.Fatal("index", scale, x, got, want)
					}
				}
				if lines := v.wrap(text, i+knight+.1); lines[0].end != 4 {
					t.Fatal("wrap", lines)
				}
				v.Label(text)
			})
		}
		r := &Renderer{}
		r.commands.ResetAtlas()
		draw := func() {
			r.commands.Begin(int(400*scale), int(120*scale), scale)
			if _, _, err := s.draw(r, 400, 120, scale); err != nil {
				t.Fatal(err)
			}
		}
		draw()
		c := cache.families[stack].sizes[cache.size]
		g := c.glyphs['♞']
		advance, _ := cache.families[b].sizes[cache.size].face.GlyphAdvance('♞')
		if g.texture == nil || g.advance != advance {
			t.Fatal("missing fallback texture or incorrect advance")
		}
		draw()
		if c.glyphs['♞'].texture != g.texture {
			t.Fatal("lost cached texture")
		}
		s.frame = func(u *UI) { u.Label("default") }
		draw()
		if len(cache.families) != 0 || c.face != nil {
			t.Fatal("retained unused faces")
		}
	}
}

func TestFontFallbackToggle(t *testing.T) {
	a, b := testFonts(t)
	stack := a.WithFallbacks(b)
	cache, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.close()
	s := windowState{cache: cache, theme: Dark()}
	r := &Renderer{}
	for i := range 60 {
		s.frame = func(u *UI) {
			theme := u.Theme
			theme.FontSize = 28
			theme.Typeface = a
			if i%2 == 0 {
				theme.Typeface = stack
			}
			u.WithTheme(theme, func(v *UI) {
				v.Label("☀ ☁ ☂ ☃ ♔ ♕ ♖ ♗ ♘ ♙")
				v.Label("✓ ✔ ✗ ✘ გამარჯობა Բարև")
			})
		}
		scale := float32(2)
		if i >= 32 {
			scale = 1.25
		}
		s.beginFrame(r, int(720*scale), int(240*scale), scale)
		if _, _, err := s.draw(r, 720, 240, scale); err != nil {
			t.Fatalf("toggle %d: %v", i, err)
		}
		if r.commands.Frame.AtlasDirty != (i < 2 || i == 32 || i == 33) {
			t.Fatalf("unexpected atlas upload at toggle %d", i)
		}
		r.commands.Frame.AtlasDirty = false
	}
}

func TestTypefaceCache(t *testing.T) {
	f, err := NewTypeface("Mono", gomono.TTF)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewTypeface("Bad", []byte("bad")); err == nil {
		t.Fatal("accepted invalid font")
	}
	show := true
	s, draw := widgetFrames(t, func(u *UI) {
		regular := u.MeasureText("iiii").W
		if show {
			theme := u.Theme
			theme.Typeface = f
			u.WithTheme(theme, func(v *UI) {
				if v.MeasureText("iiii").W == regular {
					t.Fatal("font ignored")
				}
				v.Label("abcd")
			})
		}
		if u.MeasureText("iiii").W != regular {
			t.Fatal("font leaked")
		}
	})
	if len(s.cache.families) != 1 {
		t.Fatal("missing font")
	}
	show = false
	draw()
	if len(s.cache.families) != 0 {
		t.Fatal("unused font retained")
	}
}
