//go:build !sdl3

package goi

import (
	"slices"
	"testing"
)

func TestRouterLocations(t *testing.T) {
	r := NewRouter("/movies/a%2Fb/season/3?q=hello+world&q=again")
	if p, ok := r.Match("/movies/:id/season/:n"); !ok || p["id"] != "a/b" || p["n"] != "3" || r.Query("q") != "hello world" {
		t.Fatal(p, r.Location())
	}
	for _, pattern := range []string{"/movies/:id", "/movies/:x/season/:x", "/movies/:/season/:n", "/movies/:id/season/:n/"} {
		if _, ok := r.Match(pattern); ok {
			t.Error(pattern)
		}
	}
	for _, raw := range []string{"", "profile", "//host", "/a//b", "/%2e./a", "/a/./b", "/a\\b", "/#fragment", "/%zz", "/?a=%zz", "https://example.org/"} {
		if r.Push(raw) || r.Replace(raw) {
			t.Errorf("accepted %q", raw)
		}
	}
	if !r.Push("/search?q=à la carte") || r.Location() != "/search?q=%C3%A0%20la%20carte" || r.Query("q") != "à la carte" {
		t.Fatal(r.Location())
	}
	r.LinkOrigin = "goiroutes://app"
	if r.OpenURL("goiroutes://other/movies") || r.OpenURL("goiroutes://user@app/profile") || r.OpenURL("https://app/profile") ||
		!r.OpenURL("goiroutes://app/movies/42?tab=cast") || r.Path() != "/movies/42" || r.Query("tab") != "cast" {
		t.Fatal(r.Location())
	}
}

func TestRouterHistory(t *testing.T) {
	r := NewRouter("/a")
	r.SetState("original")
	if r.Back() || r.Push("/a") || !r.Push("/b") || !r.Replace("/c") || !r.Back() || r.State() != "original" {
		t.Fatal(r.Location())
	}
	if !r.Replace("/a?q=test") || r.State() != "original" || !r.CanForward() {
		t.Fatal("query replacement discarded visit")
	}
	paths, current := r.History()
	if !slices.Equal(paths, []string{"/a?q=test", "/c"}) || current != 0 {
		t.Fatal(paths, current)
	}
	if !r.Push("/d") || r.CanForward() || r.Forward() || r.State() != nil {
		t.Fatal("stale forward history")
	}
	if !r.Restore(paths, current) || !r.Forward() || r.Path() != "/c" || r.Restore([]string{"/a", "bad"}, 0) || r.Path() != "/c" {
		t.Fatal("restore must be atomic")
	}
}

func TestRouterWindow(t *testing.T) {
	r := NewRouter("/home")
	var changes int
	var dialog bool
	frame := func(u *UI) {
		if r.Changed() {
			changes++
		}
		if r.Path() == "/home" {
			u.RouteLink("link", "Details", "/details")
			for range 20 {
				u.Label("Content")
			}
		} else {
			u.Button("return", "Return")
		}
		u.Modal("dialog", &dialog, ModalOptions{}, func(m *UI) { m.Button("ok", "OK") })
	}
	o := HeadlessOptions{Router: r, Width: 300, Height: 250}
	v, err := NewHeadless(o, frame)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if _, err := NewHeadless(o, frame); err == nil {
		t.Fatal("router shared between windows")
	}
	draw := func() {
		t.Helper()
		if _, err := v.Draw(); err != nil {
			t.Fatal(err)
		}
	}
	draw()
	draw()
	if changes != 1 || v.Back() {
		t.Fatal("root should defer to host")
	}
	if err := v.Click("link"); err != nil {
		t.Fatal(err)
	}
	draw()
	v.s.scroll = 50
	draw()
	if changes != 2 || r.Path() != "/details" || v.s.scroll != 0 {
		t.Fatal(changes, r.Location(), v.s.scroll)
	}
	dialog = true
	draw()
	if !v.Back() {
		t.Fatal("modal missed Back")
	}
	draw()
	if dialog || r.Path() != "/details" {
		t.Fatal("modal and route dismissed together")
	}
	r.Allow = func(from, to string) bool { return false }
	if !v.Back() || r.Path() != "/details" || r.Push("/other") {
		t.Fatal("veto must consume Back")
	}
	r.Allow = nil
	v.Press(KeyLeft, ModAlt)
	draw()
	if r.Path() != "/home" || v.s.scroll != 50 || v.s.focus != "link" {
		t.Fatal(r.Location(), v.s.scroll, v.s.focus)
	}
	v.Press(KeyRight, ModAlt)
	draw()
	if r.Path() != "/details" || !v.Back() || v.Back() {
		t.Fatal(r.Location())
	}
	v.Close()
	if !r.Restore([]string{"/"}, 0) {
		t.Fatal("window still attached")
	}
}
