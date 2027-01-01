// A single-process desktop with mock applications and settings. Run in a
// disposable compositor using scripts/try-layers.py --sway showcase.
package main

import (
	"fmt"
	"image"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/examples/internal/layerdemo"
	"github.com/loissascha/goi/layer"
)

func main() {
	a := layer.NewApp()
	base := layerdemo.Options("goi-showcase", 6, 32)
	var panel, launcher, popup, notice *layer.Surface
	active := "Desktop"
	volume := float32(52)
	wifi, muted := true, false
	date, month := time.Now(), time.Now()

	// Each selection updates just the panel and a short-lived notification.
	selectApp := func(name string) {
		active = name
		panel.RequestRedraw()
		if notice != nil {
			notice.Close()
		}
		o := layer.Options{Namespace: "goi-notice", Layer: layer.Overlay, Anchor: layer.AnchorTop,
			Margins: layer.Margins{Top: 8}, Width: 300, Height: 90, Transparent: true,
			Renderer: base.Renderer, Theme: base.Theme, InputRegion: []image.Rectangle{}}
		var enter goi.Animation
		var until time.Time
		var current *layer.Surface
		o.OnClose = func() {
			if notice == current {
				notice = nil
			}
		}
		var err error
		current, err = a.Open(o, func(u *goi.UI) {
			if until.IsZero() {
				until = u.Now().Add(2 * time.Second)
			}
			if !u.Now().Before(until) {
				u.Close()
				return
			}
			u.RequestRedrawAt(until)
			t := u.Animate(&enter, 1, 180*time.Millisecond)
			if t == 0 {
				return
			}
			box := goi.Rect{X: 12, Y: 12 - 16*(1-t), W: 276, H: 50}
			shadow := u.Theme.Elevation(2)
			shadow.Color.A = uint8(t * float32(shadow.Color.A))
			layerdemo.Check(u.DrawShadow(box, 14, shadow))
			bg, fg := u.Theme.Accent, u.Theme.OnAccent
			if fg.A == 0 {
				fg = u.PrimaryButton().Text
			}
			bg.A, fg.A = uint8(255*t), uint8(255*t)
			layerdemo.Check(u.DrawPaint(goi.Solid(bg), box, 14))
			layerdemo.Check(u.DrawText("Selected: "+name, box, goi.LabelStyle{Align: goi.AlignCenter, Text: fg}))
		})
		layerdemo.Check(err)
		notice = current
		fmt.Println("Selected:", name)
	}
	openLauncher := func() {
		if launcher != nil {
			return
		}
		o, draw := layerdemo.Launcher(layer.Options{Namespace: "goi-search", Renderer: base.Renderer, Theme: layerdemo.Theme(base.Theme, 14, 38)}, selectApp)
		o.OnClose = func() { launcher = nil }
		var err error
		launcher, err = a.Open(o, draw)
		layerdemo.Check(err)
	}
	settings := func(u *goi.UI) {
		u.Label(fmt.Sprintf("Volume    %.0f%%", volume))
		u.Slider("volume", &volume, 0, 100)
		u.Toggle("mute", "Mute", &muted)
		u.Toggle("wifi", "Wi-Fi", &wifi)
	}
	calendar := func(u *goi.UI) {
		u.DatePicker("date", &date, &month, goi.DatePickerOptions{CellHeight: 30})
		u.Label(date.Format("Monday, January 2"), goi.LabelStyle{Align: goi.AlignCenter})
	}
	openPopup := func(col *goi.UI, id string, height int, align layer.Alignment, draw func(*goi.UI)) {
		b, ok := col.WidgetBounds(id)
		if !ok || popup != nil {
			return
		}
		anchor := image.Rect(int(b.X), int(b.Y), int(b.X+b.W), int(b.Y+b.H))
		o := layer.Options{Renderer: base.Renderer, Width: 340, Height: height, Theme: layerdemo.Theme(base.Theme, 12, 32),
			Placement: layer.Placement{Align: align, Offset: image.Pt(0, 8)}, Transparent: true,
			OnClose: func() { popup = nil; panel.RequestRedraw() }}
		var err error
		var reveal goi.Animation
		popup, err = panel.Popup(anchor, true, o, func(u *goi.UI) {
			t := u.Animate(&reveal, 1, 140*time.Millisecond)
			u.Space(6 * (1 - t))
			bg, shadow := u.Theme.PanelColor(), u.Theme.Elevation(2)
			bg.A = uint8(t * float32(bg.A))
			shadow.Color.A = uint8(t * float32(shadow.Color.A))
			u.Panel(goi.PanelStyle{Padding: 10, Radius: 12, Background: goi.Solid(bg), Shadow: shadow}, func(p *goi.UI) {
				draw(p)
				if p.Button("done", "Done", p.PrimaryButton()) {
					p.Close()
				}
			})
		})
		layerdemo.Check(err)
	}
	bar := base
	bar.Anchor = layer.AnchorTop | layer.AnchorLeft | layer.AnchorRight
	bar.Height, bar.ExclusiveZone = 44, 44
	bar.Keyboard = layer.KeyboardOnDemand
	bar.OnClose = a.Quit
	var err error
	panel, err = a.Open(bar, func(u *goi.UI) {
		now := u.Now()
		u.RequestRedrawAt(now.Truncate(time.Minute).Add(time.Minute))
		row := u.Split(goi.Fixed(100), goi.Flex(1), goi.Fixed(184), goi.Flex(1), goi.Fixed(142), goi.Fixed(68))
		if row[0].Button("apps", "Apps", u.PrimaryButton()) {
			openLauncher()
		}
		row[1].Label(active)
		if row[2].Button("clock", now.Format("Mon  2 Jan   15:04"), u.GhostButton()) {
			openPopup(row[2], "clock", 380, layer.Center, calendar)
		}
		if wifi {
			row[3].Label("Wi-Fi", goi.LabelStyle{Align: goi.AlignRight})
		}
		label := fmt.Sprintf("Settings  %.0f%%", volume)
		if muted {
			label = "Settings  Mute"
		}
		if row[4].Button("settings", label) {
			openPopup(row[4], "settings", 224, layer.End, settings)
		}
		if row[5].Button("exit", "Exit") {
			a.Quit()
		}
	})
	layerdemo.Check(err)
	dock, draw := layerdemo.Dock(layer.Options{Namespace: "goi-dock", Renderer: base.Renderer, Theme: layerdemo.Theme(base.Theme, 8, 44)}, func(name string) {
		if name == "Search" {
			openLauncher()
		} else {
			selectApp(name)
		}
	})
	dock.OnClose = a.Quit
	_, err = a.Open(dock, draw)
	layerdemo.Check(err)
	layerdemo.Check(a.Run())
}
