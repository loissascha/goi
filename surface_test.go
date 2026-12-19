package goi

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func testSurface(t testing.TB, w, h int) *Surface {
	t.Helper()
	s, err := NewSurface(w, h)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSurfaceModes(t *testing.T) {
	s := testSurface(t, 1, 1)
	view := s.Image()
	src := image.NewUniform(Color{R: 200, G: 64, B: 150, A: 128})
	// Partially transparent on both sides: only the overlapping part
	// uses the blend function. Red and green cover both overlay branches.
	for mode, want := range map[BlendMode]Color{
		BlendNormal:     {R: 155, G: 109, B: 150, A: 192},
		BlendMultiply:   {R: 105, G: 105, B: 129, A: 192},
		BlendScreen:     {R: 159, G: 159, B: 171, A: 192},
		BlendOverlay:    {R: 121, G: 146, B: 156, A: 192},
		BlendDarken:     {R: 109, G: 109, B: 150, A: 192},
		BlendLighten:    {R: 155, G: 155, B: 150, A: 192},
		BlendDifference: {R: 133, G: 133, B: 100, A: 192},
		BlendErase:      {R: 64, G: 200, B: 150, A: 64},
	} {
		s.Clear(Color{R: 64, G: 200, B: 150, A: 128})
		if err := s.Composite(src, image.Point{}, 1, CompositeOptions{Mode: mode}); err != nil {
			t.Fatal(err)
		}
		if got := view.At(0, 0); got != want || s.Image() != view {
			t.Errorf("mode %d: %v want %v", mode, got, want)
		}
	}
}

func TestSurfaceMaskClip(t *testing.T) {
	s := testSurface(t, 4, 3)
	src := image.NewNRGBA(image.Rect(3, 5, 12, 10))
	src.SetNRGBA(6, 7, Color{R: 240, A: 128})
	src.SetNRGBA(7, 7, Color{G: 255, A: 255})
	mask := image.NewAlpha(image.Rect(-5, 8, -2, 10))
	mask.SetAlpha(-3, 9, color.Alpha{A: 128})
	if err := s.Composite(src.SubImage(image.Rect(4, 6, 9, 10)), image.Pt(-1, 0), .5, CompositeOptions{Mode: BlendMultiply, Mask: mask}); err != nil {
		t.Fatal(err)
	}
	if got := s.Image().dirty; got != image.Rect(0, 0, 2, 2) {
		t.Fatal(got)
	}
	for y := range 3 {
		for x := range 4 {
			want := Color{}
			if x == 1 && y == 1 {
				want = Color{R: 240, A: 32}
			}
			if got := s.Image().At(x, y); got != want {
				t.Fatal(x, y, got)
			}
		}
	}
}

func TestSurfaceOverlap(t *testing.T) {
	s := testSurface(t, 4, 1)
	src := image.NewRGBA(image.Rect(4, 5, 8, 6))
	for i := range 4 {
		src.SetRGBA(4+i, 5, color.RGBA{R: uint8(i + 1), A: 255})
	}
	if err := s.Composite(src, image.Point{}, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.Composite(s.Image(), image.Pt(1, 0), 1); err != nil {
		t.Fatal(err)
	}
	for x, r := range []uint8{1, 1, 2, 3} {
		if got := s.Image().At(x, 0); got != (Color{R: r, A: 255}) {
			t.Fatal(x, got)
		}
	}
	if err := s.Composite(image.NewUniform(color.Opaque), image.Pt(1, 0), 1, CompositeOptions{Mask: s.Image(), Mode: BlendErase}); err != nil {
		t.Fatal(err)
	}
	for x := 1; x < 4; x++ {
		if _, _, _, a := s.Image().At(x, 0).RGBA(); a != 0 {
			t.Fatal(x, a)
		}
	}
}

func TestSurfaceLimits(t *testing.T) {
	for _, b := range []image.Point{{X: 1}, {X: -1, Y: 1}, {X: 8193, Y: 1}, {X: 4096, Y: 4097}, {X: math.MaxInt, Y: math.MaxInt}} {
		if _, err := NewSurface(b.X, b.Y); err == nil {
			t.Fatal(b)
		}
	}
	s := testSurface(t, 3, 2)
	src := image.NewUniform(color.White)
	for _, a := range []float32{-1, 1.1, float32(math.NaN())} {
		if s.Composite(src, image.Point{}, a) == nil {
			t.Fatal(a)
		}
	}
	if s.Composite(src, image.Point{}, 1, CompositeOptions{Mode: 255}) == nil {
		t.Fatal("invalid mode")
	}
	if err := s.Composite(src, image.Point{}, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.Composite(src, image.Pt(math.MinInt, 0), 1); err != nil {
		t.Fatal(err)
	}
	if s.Image().version != 0 {
		t.Fatal("changed on invalid or empty draw")
	}
}

func TestSurfacePaths(t *testing.T) {
	s := testSurface(t, 20, 20)
	var p Path
	p.MoveTo(Point{})
	p.LineTo(Point{X: 12})
	p.LineTo(Point{X: 12, Y: 12})
	p.LineTo(Point{Y: 12})
	p.Close()
	m := Transform{}.Translate(4, 4)
	if err := s.FillPath(&p, Color{B: 255, A: 128}, m); err != nil {
		t.Fatal(err)
	}
	if err := s.StrokePath(&p, Color{R: 255, A: 255}, 2, m); err != nil {
		t.Fatal(err)
	}
	for x, want := range map[int]Color{0: {}, 4: {R: 255, A: 255}, 10: {B: 255, A: 128}} {
		if got := s.Image().At(x, 10); got != want {
			t.Fatal(x, got)
		}
	}
}

func BenchmarkSurfaceComposite(b *testing.B) {
	s := testSurface(b, 800, 500)
	src := testSurface(b, 800, 500)
	src.Clear(Color{R: 210, G: 150, B: 60, A: 190})
	mask := image.NewAlpha(src.Image().Bounds())
	for i := range mask.Pix {
		mask.Pix[i] = uint8(i)
	}
	for name, o := range map[string]CompositeOptions{"normal": {}, "masked-screen": {Mode: BlendScreen, Mask: mask}} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := s.Composite(src.Image(), image.Point{}, .8, o); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
