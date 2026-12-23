//go:build !sdl3

package mobile

import (
	"errors"
	"image"
	"testing"

	"github.com/loissascha/goi/internal/render"
)

type testDevice struct {
	damage, read image.Rectangle
	failure      error
	closed       bool
}

func (*testDevice) Name() string { return "test" }
func (d *testDevice) Close()     { d.closed = true }
func (d *testDevice) RenderSurface(f *render.Frame, h *render.History) (image.Rectangle, error) {
	h.Save(f)
	return d.damage, nil
}
func (d *testDevice) Read(_ *image.RGBA, damage image.Rectangle) error {
	d.read = damage
	return d.failure
}

func TestMobileGraphics(t *testing.T) {
	fail := errors.New("GPU unavailable")
	for _, mode := range []string{"", "software", "auto", gpuAPI} {
		w := &Window{Frame: new(render.Frame)}
		w.Renderer = mode
		attempted := false
		err := w.initGraphics(func() (graphicsDevice, error) {
			attempted = true
			return nil, fail
		})
		if attempted != (mode == "auto" || mode == gpuAPI) || errors.Is(err, fail) != (mode == gpuAPI) ||
			w.Frame.LinearImages || w.RendererName() != "software" {
			t.Fatalf("mode %q: attempted=%v err=%v", mode, attempted, err)
		}
	}
}

func TestMobileReadback(t *testing.T) {
	for _, mode := range []string{"auto", gpuAPI} {
		var enc render.Encoder
		enc.ResetAtlas()
		enc.Begin(16, 8, 1)
		dst := image.NewRGBA(enc.Frame.Bounds)
		w := &Window{Frame: &enc.Frame}
		w.Renderer = mode
		d := &testDevice{}
		if err := w.initGraphics(func() (graphicsDevice, error) { return bitmapGPU{d}, nil }); err != nil ||
			!w.Frame.LinearImages || w.RendererName() != gpuAPI+": test" {
			t.Fatal("GLES selection", err)
		}
		if changed, err := w.present(dst, false); changed || err != nil || !d.read.Empty() {
			t.Fatal("read an unchanged frame", err)
		}
		if changed, err := w.present(dst, true); !changed || err != nil || d.read != dst.Rect {
			t.Fatal("new bitmap needs a full read", err)
		}
		d.damage = image.Rect(2, 1, 7, 5)
		d.failure = errors.New("lost device")
		_, err := w.present(dst, false)
		if d.read != d.damage {
			t.Fatal("unexpected readback", d.read)
		}
		if mode == gpuAPI {
			if err != d.failure || d.closed {
				t.Fatal("explicit GLES should report failure", err)
			}
			continue
		}
		if err != nil || !d.closed || w.Frame.LinearImages || w.RendererName() != "software" {
			t.Fatal("failed to switch to software", err)
		}
		select {
		case <-redraw:
		default:
			t.Fatal("fallback must wake on-demand windows")
		}
		enc.Begin(16, 8, 1)
		enc.SetDrawColor(255, 0, 0, 255)
		enc.Clear()
		if changed, err := w.present(dst, false); !changed || err != nil || dst.RGBAAt(15, 7).R != 255 {
			t.Fatal("missing software replacement frame", err)
		}
	}
}
