//go:build !sdl3

package main

import (
	"runtime"
	"testing"

	"github.com/loissascha/goi"
)

func TestPlayground(t *testing.T) {
	p := playground{name: "Sample"}
	p.edit(harbor)
	if p.invalid != nil {
		t.Fatal(p.invalid)
	}
	w, err := goi.NewHeadless(goi.HeadlessOptions{Width: 1180, Height: 790}, p.frame)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	draw := func() {
		if _, err := w.Draw(); err != nil {
			t.Fatal(err)
		}
	}
	click := func(id string) {
		if err := w.Click(id); err != nil {
			t.Fatal(err)
		}
		draw()
	}
	draw()
	click("paper")
	if p.invalid != nil || p.doc.Base != "light" {
		t.Fatal(p.invalid)
	}
	click("clear/accent")
	if p.preview.Accent != goi.Light().Accent {
		t.Fatal("color reset did not update preview")
	}
	p.tab, p.region = 1, "sidebar"
	draw()
	click("metric/height")
	if p.preview.Region("sidebar").Height == p.preview.Height {
		t.Fatal("scoped edit failed")
	}
	p.tab = 2
	draw()
	before := p.preview
	p.edit("colors.accent = ")
	draw()
	if p.invalid == nil || p.preview != before || p.save() == nil {
		t.Fatal("invalid source replaced preview or saved")
	}
	p.edit(harbor)
	draw()
	click("new")
	draw()
	click("close")
	draw()
	if runtime.GOOS == "linux" {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		if err := p.save(); err != nil {
			t.Fatal(err)
		}
		p.edit(paper)
		if p.save() == nil {
			t.Fatal("overwrote existing theme")
		}
		if err := p.load(); err != nil || p.source != harbor {
			t.Fatal("reload", err)
		}
	}
}
