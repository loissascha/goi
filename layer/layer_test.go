package layer

import (
	"errors"
	"image"
	"sync"
	"testing"

	"github.com/loissascha/goi"
)

func TestLayerOptions(t *testing.T) {
	for _, o := range []Options{{}, {Height: 20, Anchor: AnchorLeft}, {Width: 1, Height: 1, Keyboard: 3}, {Width: 1, Height: 1, Namespace: "a\x00"}, {Width: 1, Height: 1, Layer: 4}, {Width: 2, Height: 2, Output: "A", OutputID: 2}} {
		if _, err := NewApp().Open(o, func(*goi.UI) {}); !errors.Is(err, ErrInvalidOptions) {
			t.Fatal(o, err)
		}
	}
	r := RoundedRegion(image.Rect(8, 8, 232, 64), 14)
	if len(r) < 3 || r[0].Min.X <= 8 || r[len(r)/2].Min.X != 8 || r[len(r)-1].Max.Y != 64 {
		t.Fatal(r)
	}
	for i := 1; i < len(r); i++ {
		if r[i-1].Max.Y != r[i].Min.Y {
			t.Fatal(r)
		}
	}
	o := Options{Anchor: AnchorLeft | AnchorRight, Height: 20, InputRegion: []image.Rectangle{}}
	if o.config().InputRegion == nil || o.config().Validate() != nil {
		t.Fatal(o)
	}
}

func TestWorkerDispatch(t *testing.T) {
	a := NewApp()
	s := &Surface{app: a}
	var wg sync.WaitGroup
	count := 0
	for range 20 {
		wg.Go(func() {
			for range 100 {
				s.RequestRedraw()
			}
			a.Post(func() { count++ })
		})
	}
	wg.Wait()
	if len(a.queue) != 21 {
		t.Fatal(len(a.queue))
	}
	if stop, err := a.dispatch(); err != nil || stop || count != 20 {
		t.Fatal(err, stop, count)
	}
	a.Quit()
	if stop, _ := a.dispatch(); !stop {
		t.Fatal("quit")
	}
}

func TestPlacementValidation(t *testing.T) {
	for _, p := range []Placement{{Side: 4}, {Align: 3}, {Offset: image.Pt(-32769, 0)}} {
		o := Options{Width: 1, Height: 1, Placement: p}
		if _, err := NewApp().Open(o, func(*goi.UI) {}); !errors.Is(err, ErrInvalidOptions) {
			t.Fatal(p, err)
		}
		o.Placement, o.TooltipPlacement = Placement{}, p
		if _, err := NewApp().Open(o, func(*goi.UI) {}); !errors.Is(err, ErrInvalidOptions) {
			t.Fatal(p, err)
		}
	}
}

func TestNoFallback(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", t.TempDir()+"/missing")
	t.Setenv("DISPLAY", ":99999")
	err := Run(Options{Width: 20, Height: 20}, func(*goi.UI) { t.Error("unexpected frame") })
	if !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
}

func BenchmarkCoalescedRedraw(b *testing.B) {
	s := &Surface{app: NewApp()}
	for b.Loop() {
		s.RequestRedraw()
	}
}
