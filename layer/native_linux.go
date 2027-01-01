//go:build !android && !sdl3 && (goiwayland || !goix11)

package layer

import (
	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/backend/wayland"
)

// Probe returns the negotiated layer-shell version and a transient snapshot.
// Use OnOutputs for IDs valid on the app's own connection.
func Probe() (uint32, []Output, error) {
	d, err := wayland.OpenLayers()
	if err != nil {
		return 0, nil, err
	}
	defer d.Close()
	return d.Version(), d.Outputs(), nil
}

func (a *App) run() error {
	d, err := wayland.OpenLayers()
	if err != nil {
		return err
	}
	defer d.Close()
	a.display = d
	a.mu.Lock()
	a.wake = d.Wake
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.wake = nil; a.mu.Unlock(); a.display = nil }()
	return d.Run(a.dispatch, func(out []Output) {
		if a.OnOutputs != nil {
			a.OnOutputs(out)
		}
	})
}
func (s *Surface) show() error {
	if s.closed || s.view != nil {
		return nil
	}
	var parent *wayland.View
	if s.parent != nil {
		if s.parent.view == nil {
			s.finish()
			return nil
		}
		parent = s.parent.view.(*wayland.View)
	}
	o := s.opts
	if o.Theme != nil {
		s.theme = *o.Theme
	} else if goi.PrefersDark() {
		s.theme = goi.Dark()
	} else {
		s.theme = goi.Light()
	}
	ui := goi.Options{Width: o.Width, Height: o.Height, Theme: &s.theme, Font: o.Font, Renderer: o.Renderer, FixedSize: true, OnDemand: true}
	d := s.app.display.(*wayland.Layers)
	v, err := d.Open(o.config(), parent, s.anchor, s.grab, ui, s.frame, o.Transparent, s.finish)
	if err != nil {
		return err
	}
	v.OnKey = func(k string) bool {
		if o.OnKey != nil && o.OnKey(Key(k)) {
			return true
		}
		if parent != nil && Key(k) == Escape {
			s.Close()
			return true
		}
		return false
	}
	s.view = v
	return nil
}
