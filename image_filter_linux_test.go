//go:build !android && !sdl3

package goi

import (
	"image"
	"os"
	"testing"

	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/gles"
	"github.com/loissascha/goi/internal/render/software"
)

func TestPathGLES(t *testing.T) {
	compareSceneGLES(t, pathScene)
}

func TestFontFallbackGLES(t *testing.T) {
	primary, extra := testFonts(t)
	stack := primary.WithFallbacks(extra)
	compareSceneGLES(t, func(u *UI) {
		theme := u.Theme
		theme.Typeface = stack
		u.WithTheme(theme, func(v *UI) {
			v.BackgroundCanvas(func(_ *Renderer, b Rect) error {
				return v.DrawText("A♞✓\nԲա☂\nسلام é", b, LabelStyle{FontSize: 18, Height: 28})
			})
		})
	})
}

func TestSurfaceGLES(t *testing.T) {
	s := testSurface(t, 80, 100)
	s.Clear(Color{R: 35, G: 105, B: 50, A: 160})
	mask := image.NewAlpha(s.Image().Bounds())
	for i := range mask.Pix {
		mask.Pix[i] = uint8(i)
	}
	if err := s.Composite(image.NewUniform(Color{R: 255, B: 128, A: 215}), image.Pt(-5, 10), .75, CompositeOptions{Mode: BlendScreen, Mask: mask}); err != nil {
		t.Fatal(err)
	}
	compareSceneGLES(t, func(u *UI) {
		u.BackgroundCanvas(func(_ *Renderer, b Rect) error {
			return u.DrawImageLinear(s.Image(), b, ImageStretch)
		})
	})
}

func TestSurfaceUpdatesGLES(t *testing.T) {
	if os.Getenv("GOI_GLES_LIVE") != "1" {
		t.Skip("requires EGL")
	}
	d, err := gles.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := testSurface(t, 8, 8)
	s.Clear(Color{R: 255, A: 255})
	cache, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.close()
	state := windowState{cache: cache, theme: Dark(), frame: func(u *UI) {
		u.BackgroundCanvas(func(_ *Renderer, b Rect) error {
			return u.DrawImage(s.Image(), b, ImageStretch)
		})
	}}
	var r Renderer
	r.commands.ResetAtlas()
	var history render.History
	for step := range 3 {
		if step == 1 {
			patch := image.NewNRGBA(image.Rect(0, 0, 1, 1))
			patch.SetNRGBA(0, 0, Color{G: 255, A: 255})
			if err := s.Composite(patch, image.Pt(4, 4), 1); err != nil {
				t.Fatal(err)
			}
		}
		r.commands.Begin(8, 8, 1)
		if _, _, err := state.draw(&r, 8, 8, 1); err != nil {
			t.Fatal(err)
		}
		f := &r.commands.Frame
		if step == 1 && f.AtlasUpdate.Size() != image.Pt(1, 1) {
			t.Fatal(f.AtlasUpdate)
		}
		dirty, err := d.Render(f, &history)
		if err != nil || dirty.Empty() != (step == 2) {
			t.Fatal(step, dirty, err)
		}
		if (f.Pixels.RGBAAt(4, 4).G == 255) != (step > 0) || f.Pixels.RGBAAt(5, 4).R != 255 {
			t.Fatal("stale surface or adjacent pixel changed", step)
		}
	}
}

func compareSceneGLES(t *testing.T, scene func(*UI)) {
	if os.Getenv("GOI_GLES_LIVE") != "1" {
		t.Skip("requires EGL")
	}
	d, err := gles.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, scale := range []float32{1, 1.25, 2} {
		draw := func(gpu bool) *render.Frame {
			cache, err := newTextCache(nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(cache.close)
			s := windowState{cache: cache, theme: Dark(), frame: scene}
			r := &Renderer{}
			r.commands.ResetAtlas()
			r.commands.Frame.LinearImages = gpu
			r.commands.Begin(int(80*scale), int(100*scale), scale)
			if _, _, err := s.draw(r, 80, 100, scale); err != nil {
				t.Fatal(err)
			}
			return &r.commands.Frame
		}
		cpu, f := draw(false), draw(true)
		software.Rasterize(cpu)
		want := cpu.Pixels
		if _, err := d.Render(f, new(render.History)); err != nil {
			t.Fatal(err)
		}
		for i, a := range want.Pix {
			if delta := int(a) - int(f.Pixels.Pix[i]); delta < -2 || delta > 2 {
				t.Fatalf("scale %g byte %d: software %d GLES %d", scale, i, a, f.Pixels.Pix[i])
			}
		}
	}
}

func TestImageWidgetFiltersGLES(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, Color{R: 255, A: 255})
	src.SetNRGBA(1, 0, Color{B: 255, A: 128})
	compareSceneGLES(t, func(u *UI) {
		u.Image(src, 24, ImageCover)
		u.ImageNearest(src, 24, ImageStretch)
	})
}

func TestLinearImageGLES(t *testing.T) {
	if os.Getenv("GOI_GLES_LIVE") != "1" {
		t.Skip("requires EGL")
	}
	device, err := gles.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer device.Close()
	for _, scale := range []float32{1, 1.25, 2} {
		pixels := image.NewNRGBA(image.Rect(3, 5, 5, 6))
		pixels.SetNRGBA(3, 5, Color{R: 255, A: 255})
		pixels.SetNRGBA(4, 5, Color{G: 255}) // hidden color must not bleed
		src := NewDynamicImage(pixels)
		linear := false
		frame := func(u *UI) {
			u.BackgroundCanvas(func(_ *Renderer, _ Rect) error {
				dst := Rect{X: 4, Y: 4, W: 40, H: 16}
				if linear {
					if err := u.DrawImageLinear(src, dst, ImageStretch); err != nil {
						return err
					}
				} else if err := u.DrawImage(src, dst, ImageStretch); err != nil {
					return err
				}
				dst.Y += 16
				return u.DrawImage(src, dst, ImageStretch)
			})
		}
		var history render.History
		var states [2]windowState
		var rr [2]Renderer
		for i := range states {
			cache, err := newTextCache(nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(cache.close)
			states[i] = windowState{cache: cache, theme: Dark(), frame: frame}
			rr[i].commands.ResetAtlas()
			rr[i].commands.Frame.LinearImages = i == 1
		}
		for step := range 5 {
			linear = step > 0 && step < 4
			if step == 3 {
				pixels.SetNRGBA(3, 5, Color{B: 255, A: 255})
				src.MarkDirtyRect(image.Rect(3, 5, 4, 6))
			}
			for i := range states {
				r := &rr[i]
				r.commands.Begin(int(48*scale), int(40*scale), scale)
				if _, _, err := states[i].draw(r, 48, 40, scale); err != nil {
					t.Fatal(err)
				}
			}
			cpu, gpu := &rr[0].commands.Frame, &rr[1].commands.Frame
			software.Rasterize(cpu)
			if gpu.ImageVersion != 1+uint64(step/3) {
				t.Fatalf("step %d: unexpected upload %d", step, gpu.ImageVersion)
			}
			dirty, err := device.Render(gpu, &history)
			if err != nil || dirty.Empty() != (step == 2) {
				t.Fatalf("step %d: damage %v err %v", step, dirty, err)
			}
			for j, a := range cpu.Pixels.Pix {
				if delta := int(a) - int(gpu.Pixels.Pix[j]); delta < -2 || delta > 2 {
					t.Fatalf("scale %g step %d pixel (%d,%d) channel %d: CPU %d GLES %d", scale, step, (j%cpu.Pixels.Stride)/4, j/cpu.Pixels.Stride, j%4, a, gpu.Pixels.Pix[j])
				}
			}
		}
	}
}

func TestLargeLinearWindowGLES(t *testing.T) {
	if os.Getenv("GOI_GLES_LIVE") != "1" {
		t.Skip("requires EGL")
	}
	device, err := gles.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer device.Close()
	cache, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.close()
	pixels := image.NewNRGBA(image.Rect(31, 13, 31+10000, 14))
	for i := range 10000 {
		pixels.SetNRGBA(31+i, 13, Color{R: uint8(i % 200), A: 255})
	}
	src := NewDynamicImage(pixels)
	var offset int
	s := windowState{cache: cache, theme: Dark(), frame: func(u *UI) {
		u.BackgroundCanvas(func(_ *Renderer, _ Rect) error {
			return u.DrawImageLinear(src, Rect{X: -float32(offset) * 2, W: 20000, H: 16}, ImageStretch)
		})
	}}
	r := &Renderer{}
	r.commands.ResetAtlas()
	f := &r.commands.Frame
	f.LinearImages = true
	var history render.History
	for step, x := range []int{4090, 4091, 4097, 4097} {
		offset = x
		if step == 3 {
			pixels.SetNRGBA(31+x, 13, Color{B: 255, A: 255})
			src.MarkDirtyRect(image.Rect(31+x, 13, 32+x, 14))
		}
		r.commands.Begin(40, 16, 1)
		if _, _, err := s.draw(r, 40, 16, 1); err != nil {
			t.Fatal(err)
		}
		if len(cache.previews) != 0 || len(cache.images) != 1 || f.Atlas.Rect.Dx() > 1024 || f.ImageVersion != []uint64{1, 1, 2, 3}[step] {
			t.Fatalf("step %d: atlas %v version %d", step, f.Atlas.Rect, f.ImageVersion)
		}
		if _, err := device.Render(f, &history); err != nil {
			t.Fatal(err)
		}
		if step == 3 {
			if got := f.Pixels.RGBAAt(0, 0); got.B < 190 || got.B > 192 {
				t.Fatal("dirty tile", got)
			}
			continue
		}
		for i := range 40 {
			if got := f.Pixels.RGBAAt(i, 0); got.R != uint8((x+i/2)%200) {
				t.Fatalf("step %d col %d: %v", step, i, got)
			}
		}
	}
}
