// Command inspector demonstrates draggable controls and a persistent pane
// layout. The mixer is visual only. Save layout stores only the pane ratios.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/storage"
)

type layout struct{ Left, Top float32 }

var initial = layout{.65, .68}
var layouts = storage.Persistent("io.github.loissascha.goi.inspector")

func settingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "goi", "examples", "inspector.json"), nil
}

func load() layout {
	var data []byte
	var err error
	if goi.Backend == "goiweb" {
		data, err = layouts.Get(context.Background(), "layout")
	} else {
		path, e := settingsPath()
		if e != nil {
			return initial
		}
		data, err = os.ReadFile(path)
	}
	var l layout
	if err != nil || json.Unmarshal(data, &l) != nil || l.Left < 0 || l.Left > 1 || l.Top < 0 || l.Top > 1 {
		return initial
	}
	return l
}

func (l layout) save() error {
	data, err := json.Marshal(l)
	if err != nil {
		return err
	}
	if goi.Backend == "goiweb" {
		return layouts.Put(context.Background(), "layout", data)
	}
	path, err := settingsPath()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

type inspector struct {
	layout
	saving                               chan error
	board                                goi.ScrollState
	levels                               [12]float32
	pan, frequency, attack, lower, upper float32
	voices                               int
}

func db(v float32) string { return fmt.Sprintf("%.1f dB", v) }
func (a *inspector) frame(u *goi.UI) {
	bar := u.Split(goi.Flex(1), goi.Fixed(132), goi.Fixed(132))
	bar[0].Label("Mixer   /   visual demo", u.HeadingStyle())
	if bar[1].Button("reset", "Reset layout") {
		a.layout = initial
	}
	if bar[2].Button("save", "Save layout") && a.saving == nil {
		a.saving = make(chan error, 1)
		go func(l layout, done chan<- error) { done <- l.save() }(a.layout, a.saving)
	}
	select {
	case err := <-a.saving:
		a.saving = nil
		if err != nil {
			u.Toast(err.Error(), 0)
		} else {
			u.Toast("Layout saved", 0)
		}
	default:
	}
	h := u.AvailableHeight()
	panes := u.Splitter("inspector", &a.Left, h, goi.SplitterOptions{
		MinLeft: 260, MinRight: 280, Collapsible: true, ResetFraction: initial.Left,
	})
	if a.Left > 0 {
		rows := panes[0].Splitter("board", &a.Top, h, goi.SplitterOptions{
			Stacked: true, MinTop: 150, MinBottom: 128, Collapsible: true, ResetFraction: initial.Top,
		})
		if a.Top > 0 {
			a.mixer(rows[0])
		}
		if a.Top < 1 {
			rows[1].ScrollArea("range", rows[1].AvailableHeight(), nil, func(v *goi.UI) {
				v.Label("Playback range   /   seconds")
				v.RangeSlider("loop", &a.lower, &a.upper, 0, 120, goi.SliderOptions{Step: .5, Editable: true, SnapPoints: []float32{30, 60, 90}, ShowTicks: true})
				v.Label("Space switches handles. Hold Shift for finer drags.", goi.LabelStyle{Wrap: true, Height: 20, Text: v.Theme.Muted})
			})
		}
	}
	if a.Left < 1 {
		panes[1].ScrollArea("controls", h, nil, a.controls)
	}
}

func (a *inspector) mixer(u *goi.UI) {
	const pitch = 92
	tools := u.Split(goi.Flex(1), goi.Fixed(74), goi.Fixed(74))
	tools[0].Label("Channels")
	if tools[1].Button("first", "First") {
		a.board.Reveal = &goi.Rect{W: 84, H: 38}
	}
	if tools[2].Button("last", "Last") {
		a.board.Reveal = &goi.Rect{X: 11 * pitch, W: 84, H: 38}
	}
	u.ScrollArea2D("channels", u.AvailableHeight(), 12*pitch-8, &a.board, func(body *goi.UI) {
		channels := body.Columns(len(a.levels))
		for j, col := range channels {
			col.Label(fmt.Sprintf("%02d", j+1), goi.LabelStyle{Align: goi.AlignCenter})
			zero := float32(0)
			col.Slider(fmt.Sprintf("level-%d", j), &a.levels[j], -60, 6, goi.SliderOptions{
				Vertical: true, Height: 246, ShowValue: true, Format: db, DefaultValue: &zero,
				SnapPoints: []float32{-24, -12, -6, 0}, ShowTicks: true,
				Style: goi.SliderStyle{ThumbHeight: 30, ThumbWidth: 10, ThumbRadius: 3},
			})
		}
	})
}

func (a *inspector) controls(u *goi.UI) {
	zero := float32(0)
	u.Label("Inspector", u.HeadingStyle())
	u.Label("Pan")
	u.Slider("pan", &a.pan, -1, 1, goi.SliderOptions{Bipolar: true, Editable: true, DefaultValue: &zero, SnapPoints: []float32{0}, ShowTicks: true})
	u.Label("Frequency   /   Hz")
	u.Slider("frequency", &a.frequency, 20, 20000, goi.SliderOptions{Scale: goi.SliderLogarithmic, Editable: true, Format: func(x float32) string { return fmt.Sprintf("%.1f", x) }})
	u.Label("Attack")
	u.FloatField("attack", &a.attack, 0, 10, goi.FloatFieldOptions{DragSpeed: .01, Step: .01, Precision: 2, Suffix: "s"})
	u.Label("Voices")
	u.NumberField("voices", &a.voices, 1, 64, goi.NumberFieldOptions{DragSpeed: .25})
	u.Separator()
	u.Label("Drag the handles beside the numbers or type an exact value. Double-click a fader to reset it. Shift-wheel scrolls sideways.", goi.LabelStyle{Wrap: true, Height: 22, Text: u.Theme.Muted})
}

func main() {
	a := inspector{layout: load(), pan: .3, frequency: 440, attack: .25, voices: 8, lower: 15, upper: 90}
	for j := range a.levels {
		a.levels[j] = float32(-6 - (j*7)%29)
	}
	err := goi.Run(goi.Options{Title: "Goi inspector", Width: 960, Height: 660, MinWidth: 560, MinHeight: 400}, a.frame)
	if a.saving != nil {
		if e := <-a.saving; e != nil {
			log.Print(e)
		}
	}
	if err != nil {
		log.Fatal(err)
	}
}
