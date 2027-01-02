//go:build !sdl3

package themeplayground

import (
	"runtime"
	"testing"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/icons"
)

func TestIconBrowser(t *testing.T) {
	p := playground{tab: 3}
	p.edit(harbor)
	p.browser = iconBrowser{sets: []string{"lucide"}, set: icons.Lucide(), filter: "folder"}
	p.browser.search()
	if len(p.browser.items) == 0 || len(p.browser.items) >= len(icons.Names()) {
		t.Fatal("filter")
	}
	w, err := goi.NewHeadless(goi.HeadlessOptions{Width: 1180, Height: 790}, p.frame)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if _, err = w.Draw(); err != nil {
		t.Fatal(err)
	}
	if err = w.Click("recommend"); err != nil {
		t.Fatal(err)
	}
	if _, err = w.Draw(); err != nil || p.doc.Icons != "lucide" {
		t.Fatal(err, p.invalid, p.doc.Icons)
	}
}

func TestCollectionDiscovery(t *testing.T) {
	set, err := icons.FromDir("../../examples/iconset/tools")
	if err != nil {
		t.Fatal(err)
	}
	b := iconBrowser{set: set, local: set, filter: "BRU"}
	b.discover(goi.Waker{})
	deadline := time.Now().Add(time.Second)
	for b.results != nil {
		if time.Now().After(deadline) {
			t.Fatal("discovery stuck")
		}
		time.Sleep(time.Millisecond)
		b.discover(goi.Waker{})
	}
	if len(b.items) != 1 || b.items[0].ID != "brush" {
		t.Fatal(b.items)
	}
}

func TestIconRecommendation(t *testing.T) {
	p := playground{}
	p.browser.system = icons.Lucide()
	p.browser.sets = []string{"system", "lucide", "Installed"}
	p.edit(`icons="Installed"`)
	if p.invalid != nil || p.browser.index != 2 || p.browser.set.Name() != "Installed" {
		t.Fatal("recommendation not selected")
	}
	p.browser.index = 1
	p.browser.selectSet()
	p.edit("icons=\"Installed\"\nbase=\"light\"")
	if p.browser.index != 1 || p.doc.Icons != "Installed" {
		t.Fatal("preview changed saved preference")
	}
	p.edit(`icons="Absent"`)
	if p.browser.index != 0 || p.browser.set != p.browser.system || p.doc.Icons != "Absent" {
		t.Fatal("unavailable recommendation")
	}
}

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
	click("number/radius")
	w.Press('a', goi.ModShortcut)
	w.Text("12.5")
	w.Press(goi.KeyEnter, 0)
	draw()
	if p.preview.Region("sidebar").Radius != 12.5 || p.preview.Radius != 0 {
		t.Fatal("numeric edit lost precision or escaped region", p.source)
	}
	click("number/gap")
	w.Press('a', goi.ModShortcut)
	w.Text("36.1")
	w.Press(goi.KeyEnter, 0)
	draw()
	draw()
	if p.doc.Regions["sidebar"].Metrics["gap"] != 36.1 {
		t.Fatal("slider clamped a valid typed metric", p.source)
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
		name := p.name
		p.name = ""
		draw()
		click("name")
		w.Text(name)
		w.Press(goi.KeyEnter, 0)
		draw()
		if p.source != harbor {
			t.Fatal("Enter should load the typed theme", p.name, p.message)
		}
	}
}
