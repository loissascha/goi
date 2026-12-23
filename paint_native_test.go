//go:build !sdl3

package goi

import (
	"image"
	"image/color"
	"testing"

	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/software"
)

func TestSVGWidgetColors(t *testing.T) {
	data := []byte(`<svg viewBox="0 0 20 10"><rect width="10" height="10" fill="#ff0000"/><rect x="10" width="10" height="10" fill="currentColor"/></svg>`)
	icon, err := NewSVGIcon(data)
	if err != nil {
		t.Fatal(err)
	}
	logo, err := NewSVGImage(data)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.close()
	green := Color{G: 255, A: 255}
	s := windowState{cache: cache, theme: Dark(), frame: func(u *UI) {
		for _, mode := range []IconMode{IconAuto, IconOriginal, IconMonochrome} {
			u.Icon(icon, 40, IconStyle{Mode: mode, Tint: green})
		}
		u.Image(logo, 100)
	}}
	s.theme.Padding, s.theme.Gap = 0, 0
	var r Renderer
	var h render.History
	draw := func() {
		s.beginFrame(&r, 200, 220, 1)
		if _, _, err := s.draw(&r, 200, 220, 1); err != nil {
			t.Fatal(err)
		}
		software.Redraw(&r.commands.Frame, &h)
	}
	draw()
	red, g, black := color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}, color.RGBA{A: 255}
	for pt, want := range map[image.Point]color.RGBA{
		{10, 20}: red, {30, 20}: g, {10, 60}: red, {30, 60}: black, {10, 100}: g, {30, 100}: g,
		{50, 170}: red, {150, 170}: black,
	} {
		if got := r.commands.Frame.Pixels.RGBAAt(pt.X, pt.Y); got != want {
			t.Errorf("%v: got %v, want %v", pt, got, want)
		}
	}
	key := svgKey{logo.icon, image.Rect(0, 0, 200, 100), Color{A: 255}}
	first := cache.svgs[key]
	draw()
	if first == nil || cache.svgs[key] != first {
		t.Error("expected reusable 200x100 logo raster")
	}
	s.frame = func(*UI) {}
	draw()
	if len(cache.svgs) != 0 {
		t.Error("retained unused SVG rasters")
	}
}

func TestImageFitAndDamage(t *testing.T) {
	// Non-zero origin and a wider stride than the visible subimage.
	src := image.NewNRGBA(image.Rect(0, 0, 9, 5)).SubImage(image.Rect(2, 2, 6, 4)).(*image.NRGBA)
	for y := 2; y < 4; y++ {
		for i, c := range []Color{{R: 255, A: 255}, {G: 255, A: 128}, {B: 255, A: 255}, {R: 255, G: 255, A: 255}} {
			src.SetNRGBA(2+i, y, c)
		}
	}
	cache, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.close()
	s := windowState{cache: cache, theme: Dark(), frame: func(u *UI) {
		u.Background(Solid(Color{R: 100, A: 255}))
		u.Image(src, 4)
		u.Image(src, 4, ImageCover)
		u.Image(src, 4, ImageStretch)
	}}
	s.theme.Padding, s.theme.Gap = 0, 0
	var r Renderer
	var h render.History
	draw := func() image.Rectangle {
		t.Helper()
		s.beginFrame(&r, 4, 12, 1)
		if _, _, err := s.draw(&r, 4, 12, 1); err != nil {
			t.Fatal(err)
		}
		return software.Redraw(&r.commands.Frame, &h)
	}
	draw()
	check := func(x, y int, want color.RGBA) {
		t.Helper()
		if got := r.commands.Frame.Pixels.RGBAAt(x, y); got != want {
			t.Fatalf("(%d,%d) = %v, want %v", x, y, got, want)
		}
	}
	check(0, 0, color.RGBA{R: 100, A: 255})
	check(0, 1, color.RGBA{R: 255, A: 255})
	check(1, 1, color.RGBA{R: 50, G: 128, A: 255})
	// Cover crops the middle two columns. The outer samples include
	// one quarter of the adjacent column before alpha compositing.
	check(0, 4, color.RGBA{R: 101, G: 96, A: 255})
	check(3, 7, color.RGBA{R: 63, G: 63, B: 191, A: 255})
	check(3, 11, color.RGBA{R: 255, G: 255, A: 255})
	if dirty := draw(); !dirty.Empty() {
		t.Fatalf("unchanged image redrawn: %v", dirty)
	}
	src = image.NewNRGBA(src.Bounds())
	if dirty := draw(); dirty.Empty() {
		t.Fatal("replacement image at same UV missed")
	}
	check(0, 1, color.RGBA{R: 100, A: 255})
}

func TestImageWidgetFilters(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, Color{R: 255, A: 255})
	src.SetNRGBA(1, 0, Color{B: 255, A: 255})
	cache, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.close()
	green := Color{G: 255, A: 255}
	s := windowState{cache: cache, theme: Dark(), frame: func(u *UI) {
		u.Background(Solid(Color{A: 255}))
		u.Image(src, 16)
		u.ImageNearest(src, 16)
		o := ImageOptions{Radius: 6, Tint: Color{R: 128, B: 255, A: 255}, BorderWidth: 2, BorderColor: green}
		u.StyledImage(src, 16, o)
		o.Filter = ImageFilterNearest
		u.StyledImage(src, 16, o)
	}}
	s.theme.Padding, s.theme.Gap = 0, 0
	var r Renderer
	s.beginFrame(&r, 32, 64, 1)
	if _, _, err := s.draw(&r, 32, 64, 1); err != nil {
		t.Fatal(err)
	}
	software.Rasterize(&r.commands.Frame)
	at := r.commands.Frame.Pixels.RGBAAt
	for _, y := range []int{8, 40} {
		smooth, sharp := at(15, y), at(15, y+16)
		want := uint8(255)
		if y == 40 {
			want = 128
		}
		if smooth.R < want/2 || smooth.R > want/2+12 || smooth.B < 117 || smooth.B > 122 ||
			sharp != (color.RGBA{R: want, A: 255}) {
			t.Errorf("y=%d: bilinear %v, nearest %v", y, smooth, sharp)
		}
	}
	for _, y := range []int{32, 48} {
		if at(0, y) != (color.RGBA{A: 255}) || at(16, y) != color.RGBA(green) {
			t.Errorf("y=%d: corner %v, border %v", y, at(0, y), at(16, y))
		}
	}
}

func TestPanelPaintAndLayout(t *testing.T) {
	var r *Renderer
	var calls int
	s, _ := widgetFrames(t, func(u *UI) {
		u.BackgroundCanvas(func(renderer *Renderer, b Rect) error {
			r = renderer
			return u.DrawPaint(LinearGradient(Color{R: 255, A: 255}, Color{B: 255, A: 255}), b)
		})
		u.Panel(PanelStyle{
			Background:  Solid(Color{G: 255, A: 255}),
			BorderColor: Color{B: 255, A: 255},
			BorderWidth: 3,
			Padding:     10,
			Radius:      12,
		}, func(p *UI) {
			calls++
			cols := p.Columns(2)
			cols[1].Button("right", "Right")
			cols[0].Panel(PanelStyle{Padding: 4}, func(inner *UI) {
				inner.Canvas(64, func(_ *Renderer, b Rect) error {
					calls++
					// Deferred video canvases need a waker after layout ends.
					if inner.Waker() != u.Waker() {
						t.Error("deferred canvas lost its window waker")
					}
					return inner.DrawPaint(RadialGradient(Color{R: 255, A: 255}, Color{B: 255, A: 255}), b)
				})
			})
		})
		u.Button("after", "After")
	})
	if calls != 2 || len(s.targets) != 2 || s.targets[0].box.Y != 30 || s.targets[1].box.Y != 120 {
		t.Fatalf("callbacks=%d targets=%+v", calls, s.targets)
	}
	software.Rasterize(&r.commands.Frame)
	img := r.commands.Frame.Pixels
	if img.RGBAAt(24, 24).B != 255 || img.RGBAAt(50, 22).B != 255 || img.RGBAAt(50, 23).G != 255 {
		t.Fatal("panel border did not follow the rounded corner or inset width")
	}
	if img.RGBAAt(20, 20).R < 230 || img.RGBAAt(50, 25).G != 255 || img.RGBAAt(2, 299).B < 250 {
		t.Fatal("panel corners, padding or background gradient painted incorrectly")
	}
	if img.RGBAAt(113, 66).R < 240 || img.RGBAAt(35, 35).B != 255 {
		t.Fatal("nested panel covered its radial gradient")
	}
}

func TestStyledTable(t *testing.T) {
	var r *Renderer
	selected := 0
	red, green, blue := Color{R: 255, A: 255}, Color{G: 255, A: 255}, Color{B: 255, A: 255}
	widgetFrames(t, func(u *UI) {
		r = u.r
		u.Panel(PanelStyle{}, func(p *UI) {
			cols := []TableColumn{{Title: "X", Width: Fixed(100), Align: AlignRight, HeaderAlign: AlignCenter}, {}}
			p.Table("styled", cols, [][]string{{"X"}, {}, {}}, &selected, 100, TableStyle{
				HeaderHeight: 30, RowHeight: 30, HeaderBackground: LinearGradient(red, red),
				HeaderText: green, SelectionText: green, SelectionBackground: Solid(blue),
				AlternateBackground: Solid(red), ColumnSeparator: green, RowSeparator: green,
				HeaderSeparator: blue, HideSelectionIndicator: true,
			})
		})
	})
	software.Rasterize(&r.commands.Frame)
	img := r.commands.Frame.Pixels
	for _, pt := range []struct {
		x, y int
		want Color
	}{
		{20, 20, Dark().PanelColor()}, {40, 25, red}, {40, 49, blue}, {119, 65, green},
		{26, 60, blue}, {40, 79, green}, {40, 85, red}, {40, 115, Dark().Surface},
	} {
		if got := img.RGBAAt(pt.x, pt.y); got != color.RGBA(pt.want) {
			t.Fatalf("pixel (%d,%d) = %v, want %v", pt.x, pt.y, got, pt.want)
		}
	}
	// Find the first green glyph pixel, excluding the grid lines.
	for _, line := range []struct{ y, minX, maxX int }{{20, 60, 70}, {50, 95, 105}} {
		left := 119
		for y := line.y; y < line.y+29; y++ {
			for x := 21; x < left; x++ {
				if img.RGBAAt(x, y).G > 100 {
					left = x
				}
			}
		}
		if left < line.minX || left > line.maxX {
			t.Fatalf("line at %d: glyph starts at %d", line.y, left)
		}
	}
}

func TestTableScrollbarSpace(t *testing.T) {
	var r *Renderer
	selected := 0
	grid, fill := Color{G: 255, A: 255}, Color{B: 255, A: 255}
	for _, tc := range []struct{ count, reserved int }{{2, 0}, {3, 0}, {4, gutter}} {
		s, _ := widgetFrames(t, func(u *UI) {
			r = u.r
			u.Table("table", TableColumns("", ""), make([][]string, tc.count), &selected, 120, TableStyle{
				HeaderHeight: 30, RowHeight: 30, ColumnSeparator: grid, RowSeparator: grid,
				SelectionBackground: Solid(fill),
			})
		})
		software.Rasterize(&r.commands.Frame)
		img := r.commands.Frame.Pixels
		b := s.views[0].box
		width := int(b.W) - tc.reserved
		right, y := int(b.X)+width-1, int(b.Y)
		for _, pt := range []struct {
			x, y int
			want Color
		}{
			{int(b.X) + width/2 - 1, y - 10, grid},
			{right, y + 15, fill},
			{right, y + 29, grid},
		} {
			if got := img.RGBAAt(pt.x, pt.y); got != color.RGBA(pt.want) {
				t.Fatalf("%d rows: pixel (%d,%d) = %v, want %v", tc.count, pt.x, pt.y, got, pt.want)
			}
		}
		if tc.reserved > 0 && img.RGBAAt(right+1, y+29) == color.RGBA(grid) {
			t.Fatal("row separator extends into scrollbar")
		}
	}
}

func TestStyledGroupBox(t *testing.T) {
	var r *Renderer
	s, _ := widgetFrames(t, func(u *UI) {
		r = u.r
		u.GroupBox("Playback", func(body *UI) {
			body.Button("play", "Play")
		}, PanelStyle{
			Background:  Solid(Color{G: 255, A: 255}),
			BorderColor: Color{R: 255, A: 255},
			BorderWidth: 2,
			Radius:      12,
			Padding:     16,
		})
		u.Button("after", "After")
	})
	// The heading takes one row, and both rows sit inside the padding.
	if s.hit(40, 75) == "play" || s.hit(40, 83) != "play" || s.hit(40, 145) != "after" {
		t.Fatalf("group heading or padding misplaced: %+v", s.targets)
	}
	software.Rasterize(&r.commands.Frame)
	img := r.commands.Frame.Pixels
	if img.RGBAAt(20, 20).R == 255 || img.RGBAAt(50, 21).R != 255 || img.RGBAAt(50, 22).G != 255 {
		t.Fatal("group box missed rounded corners, border or background")
	}
}

func TestScrollingThumbnail(t *testing.T) {
	img := image.NewNRGBA(image.Rect(3, 5, 4, 7))
	img.SetNRGBA(3, 5, color.NRGBA{R: 255, A: 255})
	img.SetNRGBA(3, 6, color.NRGBA{B: 255, A: 255})
	var r *Renderer
	var offset float32
	show := true
	s, draw := widgetFrames(t, func(u *UI) {
		r = u.r
		if show {
			u.ScrollArea("scroll", 60, &offset, func(body *UI) {
				body.Image(img, 100)
			})
		}
	})
	key := thumbnailKey{img, image.Pt(50, 100)}
	first := s.cache.thumbnails[key]
	if first == nil || len(s.cache.previews) != 0 || first.NRGBAAt(25, 50).R < 120 || first.NRGBAAt(25, 50).B < 120 {
		t.Fatal("expected bilinear full-size thumbnail")
	}
	version := r.commands.Frame.ImageVersion
	offset = 39.75
	draw()
	if first != s.cache.thumbnails[key] || version != r.commands.Frame.ImageVersion {
		t.Fatal("fractional scrolling resampled or uploaded the same thumbnail")
	}
	software.Rasterize(&r.commands.Frame)
	p := r.commands.Frame.Pixels
	if p.RGBAAt(190, 79).B != 255 || p.RGBAAt(190, 80).B == 255 {
		t.Fatal("scrolled thumbnail incorrectly clipped")
	}
	show = false
	draw()
	if len(s.cache.thumbnails) != 0 || s.cache.thumbPixels != 0 || len(s.cache.images) != 0 {
		t.Fatal("retained invisible thumbnail")
	}
}

func TestThumbnailLimitsAndAlpha(t *testing.T) {
	var c textCache
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{G: 255})
	b := Rect{W: 10, H: 4}
	p := c.thumbnail(src, b, 1.25)
	if p.Rect.Size() != image.Pt(13, 5) || p.NRGBAAt(6, 2).G != 0 || p.NRGBAAt(6, 2).R < 250 {
		t.Fatal("fractional size or hidden color bleed", p.NRGBAAt(6, 2))
	}
	if c.thumbnail(src, b, 1) == p || c.thumbnail(NewDynamicImage(src), b, 1) != nil ||
		c.thumbnail(src, Rect{W: 2000, H: 2000}, 1) != nil {
		t.Fatal("size, mutable source or per-image limit")
	}
	c.thumbPixels = 4 << 20
	if c.thumbnail(src, b, 2) != nil || c.thumbnail(src, b, 1.25) != p {
		t.Fatal("full cache must still serve existing entries")
	}
}

func TestPanelImageScrollClip(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 2))
	img.SetNRGBA(0, 0, Color{R: 255, A: 255})
	img.SetNRGBA(0, 1, Color{B: 255, A: 255})
	var r *Renderer
	offset := float32(50)
	widgetFrames(t, func(u *UI) {
		r = u.r
		u.ScrollArea("scroll", 40, &offset, func(body *UI) {
			body.Panel(PanelStyle{
				Background:  ImageBackground(img, ImageStretch),
				BorderColor: Color{G: 255, A: 255},
				BorderWidth: 1,
			}, func(p *UI) {
				p.Canvas(100, func(*Renderer, Rect) error { return nil })
			})
		})
	})
	software.Rasterize(&r.commands.Frame)
	pixels := r.commands.Frame.Pixels
	if pixels.RGBAAt(20, 40).G != 255 || pixels.RGBAAt(21, 40).B != 255 || pixels.RGBAAt(20, 60).G == 255 {
		t.Fatal("panel border missed the image edge or escaped the scroll clip")
	}
	if pixels.RGBAAt(30, 20).B != 255 || pixels.RGBAAt(30, 19).R == 255 || pixels.RGBAAt(30, 60).B == 255 {
		t.Fatal("scrolled panel refit or drew outside the viewport")
	}
}
