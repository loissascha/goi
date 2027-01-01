//go:build !android && !sdl3 && (goiwayland || !goix11)

package layer

import (
	"errors"
	"fmt"
	"image"
	"os"
	"testing"
	"time"

	"github.com/loissascha/goi"
)

// TestLiveRegions is driven only by try-layers.py on an isolated X server.
// Both surfaces are opaque so visual alpha cannot explain a passed click.
func TestLiveRegions(t *testing.T) {
	if os.Getenv("GOI_LAYER_REGIONS") != "1" {
		t.Skip("use try-layers.py --check")
	}
	a := NewApp()
	renderer := os.Getenv("GOI_LAYER_RENDERER")
	theme := goi.Dark()
	theme.Padding, theme.Height = 0, 120
	o := Options{Layer: Top, Namespace: "under", Width: 240, Height: 120, Theme: &theme, Renderer: renderer}
	var top *Surface
	var hits string
	button := func(name string) func(*goi.UI) {
		return func(u *goi.UI) {
			if !u.Button("button", name) {
				return
			}
			hits += name
			switch hits {
			case "A": // outside the upper input region
			case "AB":
				if err := top.SetInputRegion([]image.Rectangle{}); err != nil {
					t.Error(err)
				}
			case "ABA":
				if err := top.SetInputRegion(nil); err != nil {
					t.Error(err)
				}
			default:
				a.Quit()
			}
		}
	}
	if _, err := a.Open(o, button("A")); err != nil {
		t.Fatal(err)
	}
	o.Namespace, o.Layer = "over", Overlay
	o.InputRegion = []image.Rectangle{image.Rect(60, 0, 180, 120)}
	var err error
	top, err = a.Open(o, button("B"))
	if err != nil {
		t.Fatal(err)
	}
	timer := time.AfterFunc(5*time.Second, a.Quit)
	defer timer.Stop()
	if err = a.Run(); err != nil || hits != "ABAB" {
		t.Fatal(hits, err)
	}
}

func TestLiveLayers(t *testing.T) {
	if os.Getenv("GOI_LAYER_TEST") != "1" {
		t.Skip("use scripts/check-layers.py")
	}
	ver, out, err := Probe()
	if err != nil || len(out) != 2 || ver == 0 {
		t.Fatal(ver, out, err)
	}
	t.Log(ver, out)
	t.Run("twelve", func(t *testing.T) {
		a := NewApp()
		start := time.Now()
		theme := goi.Dark()
		var ready, closed int
		for i := range 12 {
			seen := false
			o := Options{Namespace: "goi-stress", Width: 148, Height: 44, Layer: Top, Anchor: AnchorTop | AnchorLeft,
				Margins: Margins{Left: 160 * (i % 4), Top: 52 * (i / 4)}, Theme: &theme,
				OnClose: func() { closed++ }}
			if _, err := a.Open(o, func(u *goi.UI) {
				u.Label("Desktop")
				if !seen {
					seen = true
					ready++
					if ready == 12 {
						t.Log("cold first draws", time.Since(start))
						time.AfterFunc(250*time.Millisecond, a.Quit)
					}
				}
			}); err != nil {
				t.Fatal(err)
			}
		}
		timer := time.AfterFunc(6*time.Second, a.Quit)
		defer timer.Stop()
		if err := a.Run(); err != nil || ready != 12 || closed != 12 {
			t.Fatal(ready, closed, err)
		}
	})
	if err := Run(Options{Width: 100, Height: 100, Renderer: "invalid"}, func(*goi.UI) { t.Error("frame on invalid renderer") }); err == nil {
		t.Fatal("invalid renderer accepted")
	}
	if err := Run(Options{Width: 100, Height: 100, Output: "absent-output"}, func(*goi.UI) { t.Error("unexpected output") }); !errors.Is(err, ErrOutputUnavailable) {
		t.Fatal(err)
	}
	if err := Run(Options{Width: 100, Height: 100, Layer: Top}, func(u *goi.UI) { u.Window().Minimize() }); !errors.Is(err, ErrUnsupportedFeature) {
		t.Fatal(err)
	}
	for _, renderer := range []string{"software", "gles"} {
		t.Run(renderer, func(t *testing.T) {
			a := NewApp()
			var panels []*Surface
			var counts [2]int
			var stage, popups, closed int
			var updated bool
			var second Options
			check := func(f func()) { time.AfterFunc(300*time.Millisecond, func() { a.Post(f) }) }
			var cycle func()
			cycle = func() {
				if popups == 5 || os.Getenv("GOI_LAYER_POPUPS") != "1" {
					a.Quit()
					return
				}
				mapped := false
				_, err := panels[0].Popup(image.Rect(8, 4, 36, 32), false, Options{Renderer: renderer, Width: 120, Height: 90, OnClose: cycle}, func(u *goi.UI) {
					u.Label("popup")
					if !mapped {
						mapped = true
						return
					}
					popups++
					u.Close()
				})
				if err != nil {
					t.Error(err)
					a.Quit()
				}
			}
			a.OnOutputs = func(out []Output) {
				if len(panels) != 0 {
					return
				}
				for i, o := range out {
					opts := Options{Namespace: "goi-test", OutputID: o.ID, Layer: Top, Anchor: AnchorTop | AnchorLeft | AnchorRight, Height: 40, ExclusiveZone: 40, Transparent: true, Renderer: renderer, OnClose: func() { closed++ }}
					if i == 1 {
						second = opts
					}
					p, err := a.Open(opts, func(u *goi.UI) {
						counts[i]++
						if i == 1 && u.Height == 56 && u.Theme.Background == goi.Light().Background {
							updated = true
						}
						if u.Width <= 0 || (u.Height != 40 && u.Height != 56) {
							t.Errorf("size %v x %v", u.Width, u.Height)
						}
						u.Label(fmt.Sprintf("%d", stage))
					})
					if err != nil {
						t.Error(err)
						a.Quit()
						return
					}
					panels = append(panels, p)
				}
				var last [2]int
				var stable func()
				stable = func() {
					// Cold driver initialization may exceed one check interval.
					// Start measuring only after both panels have settled.
					if counts[0] == 0 || counts[1] == 0 || counts != last {
						last = counts
						check(stable)
						return
					}
					before := counts
					stage++
					panels[0].RequestRedraw()
					check(func() {
						if counts[0] <= before[0] || counts[1] != before[1] {
							t.Errorf("redraw %v -> %v", before, counts)
						}
						panels[1].Hide()
						panels[1].Show()
						check(func() {
							if counts[1] <= before[1] {
								t.Error("show did not redraw")
							}
							t.Log("frames", counts)
							second.Height, second.ExclusiveZone = 56, 56
							if err := panels[1].Update(second); err != nil {
								t.Error(err)
							}
							if err := panels[1].SetTheme(goi.Light()); err != nil {
								t.Error(err)
							}
							if err := panels[1].SetInputRegion([]image.Rectangle{}); err != nil {
								t.Error(err)
							}
							check(func() {
								if !updated {
									t.Error("no resize/theme update")
								}
								cycle()
							})
						})
					})
				}
				check(stable)
			}
			timer := time.AfterFunc(10*time.Second, a.Quit)
			defer timer.Stop()
			if err := a.Run(); err != nil {
				t.Fatal(err)
			}
			if closed != 2 || stage != 1 || !updated || os.Getenv("GOI_LAYER_POPUPS") == "1" && popups != 5 {
				t.Fatal(closed, stage, popups)
			}
		})
	}
}
