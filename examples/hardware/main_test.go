//go:build !sdl3

package main

import (
	"context"
	"strings"
	"testing"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/storage"
)

func TestDotZoom(t *testing.T) {
	a := newLab()
	h, err := goi.NewHeadless(goi.HeadlessOptions{Width: 390, Height: 790}, a.touch)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if _, err := h.Draw(); err != nil {
		t.Fatal(err)
	}
	h.Move(190, 200)
	h.Scroll(0, -180) // mobile pinch doubling the distance
	if _, err := h.Draw(); err != nil {
		t.Fatal(err)
	}
	if a.size != 72 {
		t.Fatalf("diameter = %v, want 72", a.size)
	}
}

// Node 24 has no sessionStorage by default. Keep the save/reload assertions
// independent of the host; the browser suite exercises actual web storage.
type memoryResults map[string][]byte

func (m memoryResults) Get(_ context.Context, key string) ([]byte, error) {
	data, ok := m[key]
	if !ok {
		return nil, storage.ErrNotFound
	}
	return data, nil
}

func (m memoryResults) Put(_ context.Context, key string, data []byte) error {
	m[key] = data
	return nil
}

func TestHardwareNavigation(t *testing.T) {
	a := newLab()
	a.store = memoryResults{}
	defer a.stop()
	h, err := goi.NewHeadless(goi.HeadlessOptions{Width: 390, Height: 790}, a.frame)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	draw := func() {
		t.Helper()
		if _, err := h.Draw(); err != nil {
			t.Fatal(err)
		}
	}
	click := func(id string) {
		t.Helper()
		if err := h.Click(id); err != nil {
			t.Fatal(err)
		}
		draw()
		draw()
	}
	draw()
	for _, field := range []string{"Revision:", "Renderer:", "effective DPI", "Storage: Untested", "Notifications: Untested", "WebView: Untested"} {
		if !strings.Contains(a.report(), field) {
			t.Fatal(a.report())
		}
	}
	for i, c := range checks {
		if c.title == "Camera" {
			continue
		} // avoid device discovery
		click(c.title)
		if a.page != i+1 || a.stream != nil || a.input != nil || a.clip != nil || a.player != nil || a.task != nil {
			t.Fatal(c.title)
		}
		click("Back")
		if a.page != 0 || len(a.results) != 0 {
			t.Fatal(c.title)
		}
	}
	click("Text & clipboard")
	a.password = "test-private"
	a.draft = "test-draft"
	click("Pass")
	if a.password != "" || a.results["Text & clipboard"] != "Pass" {
		t.Fatal(a.results)
	}
	click("Text & clipboard")
	click("Fail")
	a.flush()
	b := newLab()
	b.store = a.store
	b.load()
	if b.results["Text & clipboard"] != "Fail" || strings.Contains(a.report(), "test-") {
		t.Fatal(a.report())
	}
}
