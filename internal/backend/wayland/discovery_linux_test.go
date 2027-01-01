//go:build !android && !sdl3 && (goiwayland || !goix11)

package wayland

import "testing"

func TestOutputSnapshot(t *testing.T) {
	c, s := pair(t)
	c.discovery = &discovery{}
	c.registry = 9
	s.send(9, 0, 50, "wl_output", 6)
	s.send(9, 0, 51, "zxdg_output_manager_v1", 3)
	s.send(9, 0, 52, "zwlr_layer_shell_v1", 5)
	for range 3 {
		if err := c.nextEvent(); err != nil {
			t.Fatal(err)
		}
	}
	o := c.outputs[11]
	if o.version != 4 || c.discovery.version != 4 || o.info.xdg == 0 {
		t.Fatal(o, c.discovery)
	}
	s.send(11, 0, 0, 0, 600, 400, 0, "Vendor", "Screen", 1)
	s.send(11, 1, 1, 3840, 2160, 60000)
	s.send(11, 3, 2)
	s.send(11, 4, "DP-1")
	s.send(o.info.xdg, 0, -1080, 0)
	s.send(o.info.xdg, 1, 1080, 1920)
	for range 6 {
		if err := c.nextEvent(); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.snapshot()) != 0 {
		t.Fatal("partial output")
	}
	if err := c.dispatch(11, 2, nil); err != nil {
		t.Fatal(err)
	}
	v := c.snapshot()[0]
	if v.X != -1080 || v.Height != 1920 || v.Scale != 2 || v.Name != "DP-1" || v.Make != "Vendor" || v.Transform != 1 || v.PixelWidth != 3840 || v.WidthMM != 600 || v.RefreshMilliHz != 60000 {
		t.Fatal(v)
	}
	if err := c.dispatch(9, 1, words(50)); err != nil || len(c.snapshot()) != 0 {
		t.Fatal(err)
	}
}
