package goi

import "testing"

func TestRouterInputOptIn(t *testing.T) {
	s := &windowState{}
	in := s.backendInput()
	if in.Navigate != nil || in.NavigateKey(keyLeft, ModAlt, false) || in.Back() {
		t.Fatal("unconfigured shortcuts must remain available")
	}
	r := NewRouter("/")
	if err := s.attachRouter(r, true); err != nil {
		t.Fatal(err)
	}
	defer s.detachRouter()
	in = s.backendInput()
	r.Push("/profile")
	r.Push("/settings")
	in.NavigateKey(keyLeft, ModAlt, false)
	in.NavigateKey(keyLeft, ModAlt, true)
	if r.Path() != "/profile" {
		t.Fatal("held Alt+Left skipped a visit")
	}
	in.Navigate(true)
	if r.Path() != "/settings" {
		t.Fatal("mouse forward missed")
	}
	s.focus = "search"
	s.targets = []target{{id: "search", edit: true}}
	if !in.Back() || in.Editing() || r.Path() != "/settings" {
		t.Fatal("Back should dismiss the editor first")
	}
	if !in.Back() || r.Path() != "/profile" || !in.Back() || in.Back() {
		t.Fatal("Back must reach the host only at root")
	}
}
