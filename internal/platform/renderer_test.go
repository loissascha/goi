//go:build !sdl3

package platform

import (
	"errors"
	"testing"

	"github.com/loissascha/goi/internal/render"
)

func TestDesktopRenderer(t *testing.T) {
	unavailable := errors.New("device unavailable")
	for _, tc := range []struct {
		name, renderer string
		openErr        error
		attempt, gpu   bool
		wantErr        error
	}{
		{"default", "", nil, false, false, nil},
		{"software", "software", nil, false, false, nil},
		{"automatic", "auto", nil, true, true, nil},
		{"fallback", "auto", unavailable, true, false, nil},
		{"explicit", "gles", nil, true, true, nil},
		{"explicit failure", "gles", unavailable, true, false, unavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &Window{Frame: new(render.Frame)}
			w.Renderer = tc.renderer
			if err := w.checkRenderer("gles"); err != nil {
				t.Fatal(err)
			}
			attempted := false
			device, err := openDesktopGPU(w, func() (*int, error) {
				attempted = true
				if tc.openErr != nil {
					return nil, tc.openErr
				}
				return new(int), nil
			})
			if err != tc.wantErr || attempted != tc.attempt || (device != nil) != tc.gpu || w.Frame.LinearImages != tc.gpu {
				t.Fatalf("attempted=%v device=%v linear=%v err=%v", attempted, device, w.Frame.LinearImages, err)
			}
		})
	}
	w := new(Window)
	w.Renderer = "metal"
	if w.checkRenderer("gles") == nil {
		t.Fatal("accepted a renderer for another backend")
	}
}
