package goi

import (
	"image"
	"testing"
	"time"
)

func TestAppWindowlessQuit(t *testing.T) {
	a := NewApp(AppOptions{})
	// A pending window can be canceled before Run, without opening a display.
	if !a.OpenWindow(Options{}, func(*UI) { t.Error("canceled window opened") }) {
		t.Fatal("open rejected")
	}
	a.CloseWindow()
	ready := make(chan struct{})
	a.actions <- func() { close(ready) }
	done := make(chan error, 1)
	go func() { done <- a.Run() }()
	select {
	case <-ready:
	case <-time.After(time.Second):
		t.Fatal("windowless app did not dispatch")
	}
	a.Quit()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("quit did not wake app")
	}
	if a.OpenWindow(Options{}, func(*UI) {}) || a.Run() == nil {
		t.Fatal("reused a stopped app")
	}
}

func TestAppWindowDefaultsAndReplacement(t *testing.T) {
	icon := image.NewRGBA(image.Rect(0, 0, 2, 2))
	a := NewApp(AppOptions{ID: "io.example.Test", Name: "Test", Icon: icon})
	defer a.Quit()
	if err := a.SetTray(TrayOptions{}); err != nil {
		t.Fatal(err)
	}
	frame := func(*UI) {}
	if !a.OpenWindow(Options{}, frame) || a.OpenWindow(Options{}, frame) {
		t.Fatal("expected one pending window")
	}
	o := a.next.options
	if o.AppID != "io.example.Test" || o.Title != "Test" || o.Icon != icon || a.tray.Icon != icon || a.tray.Title != "Test" {
		t.Fatal("identity was not inherited")
	}
	a.active, a.next = true, nil
	if a.OpenWindow(Options{}, frame) {
		t.Fatal("second simultaneous window accepted")
	}
	a.CloseWindow()
	if !a.OpenWindow(Options{Title: "Settings", AppID: "io.example.Settings"}, frame) || !a.dispatch() {
		t.Fatal("replacement did not request teardown")
	}
	if o := a.next.options; o.Title != "Settings" || o.AppID != "io.example.Settings" {
		t.Fatal("window overrides lost")
	}
}
