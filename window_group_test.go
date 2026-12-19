package goi

import (
	"strings"
	"testing"
)

func TestWindowGroupQueue(t *testing.T) {
	g := NewWindowGroup()
	frame := func(*UI) { t.Error("canceled frame ran") }
	if g.Open("", Options{}, frame) || g.Open("a", Options{}, nil) {
		t.Fatal("invalid request accepted")
	}
	if !SupportsMultiWindow {
		if g.Open("a", Options{}, frame) || g.Run() == nil {
			t.Fatal("unsupported group")
		}
		return
	}
	if !g.Open("a", Options{}, frame) || !g.Open("b", Options{}, frame) || g.Open("a", Options{}, frame) {
		t.Fatal("ID reservation")
	}
	g.Close("a")
	if g.IsOpen("a") || !g.IsOpen("b") || !g.Open("a", Options{}, frame) {
		t.Fatal("cancel and reopen")
	}
	g.Quit()
	if g.IsOpen("b") || g.Run() != nil || g.Run() == nil || g.Open("c", Options{}, frame) {
		t.Fatal("stopped group")
	}
}

func TestWindowGroupError(t *testing.T) {
	if !SupportsMultiWindow {
		t.Skip("requires independent window loops")
	}
	g := NewWindowGroup()
	g.Open("invalid", Options{Title: "\x00"}, func(*UI) { t.Error("invalid window ran") })
	if err := g.Run(); err == nil || !strings.Contains(err.Error(), `window "invalid"`) || g.IsOpen("invalid") {
		t.Fatal(err)
	}
}
