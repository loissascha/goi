package goi

import "testing"

func TestWindowLimits(t *testing.T) {
	o := Options{MinWidth: 850, MaxHeight: 400, FixedSize: true}
	if err := o.configureWindow(); err != nil {
		t.Fatal(err)
	}
	if o.Width != 850 || o.Height != 400 || o.MaxWidth != 850 || o.MinHeight != 400 {
		t.Fatalf("inconsistent fixed dimensions: %+v", o)
	}
	for _, bad := range []Options{{MinWidth: 20, MaxWidth: 10}, {MinHeight: -1}, {Maximized: true, FixedSize: true}, {Maximized: true, Fullscreen: true}} {
		if bad.configureWindow() == nil {
			t.Fatalf("invalid options accepted: %+v", bad)
		}
	}
}

func TestFrameWindowLifetime(t *testing.T) {
	var calls int
	s := &windowState{window: WindowState{Title: "First"}}
	s.driver.Title = func(title string) error { calls++; return nil }
	u := UI{frameState: &frameState{window: s}}
	w := u.Window()
	w.HideCursor()
	if !s.backendConfig(Options{}).CursorHidden() {
		t.Fatal("live window ignored cursor request")
	}
	s.hideCursor = false
	w.SetTitle("Second")
	w.SetTitle("Second")
	if w.State().Title != "Second" {
		t.Fatal("title not updated")
	}
	u.ended = true
	w.HideCursor()
	w.SetTitle("Stale")
	if calls != 1 || s.window.Title != "Second" || s.hideCursor {
		t.Fatal("stale handle changed the window")
	}
}
