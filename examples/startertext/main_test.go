//go:build !sdl3

package main

import (
	"flag"
	"image"
	"testing"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/goitest"
)

var update = flag.Bool("update", false, "replace the text counter reference PNG")

func TestCounter(t *testing.T) {
	window, err := goi.NewHeadless(goi.HeadlessOptions{Width: 540, Height: 380}, counter())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(window.Close)
	draw := func() *image.RGBA {
		t.Helper()
		frame, err := window.Draw()
		if err != nil {
			t.Fatal(err)
		}
		return frame
	}
	draw()
	window.Press(goi.KeyTab, goi.ModNone)
	window.Text("one two")
	draw()
	if err := window.Click("spaces"); err != nil {
		t.Fatal(err)
	}
	goitest.Screenshot(t, "testdata/counter.png", draw(), *update)
}
