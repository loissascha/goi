package main

import (
	"fmt"

	"github.com/loissascha/goi"
)

type workspaceDemo struct {
	nodes    []goi.TreeNode
	selected string
	ratio    float32
	monitor  bool
	gain     int
}

func newWorkspace() workspaceDemo {
	w := workspaceDemo{ratio: 0.36, monitor: true, gain: 60, selected: "North Pier"}
	for j, region := range []string{"Coast", "Mountains", "Valley"} {
		branch := goi.TreeNode{ID: region, Label: region, Expanded: j == 0}
		for _, name := range stationNames[j*4 : j*4+4] {
			branch.Children = append(branch.Children, goi.TreeNode{ID: name, Label: name})
		}
		w.nodes = append(w.nodes, branch)
	}
	return w
}

func (w *workspaceDemo) expand(open bool) {
	for j := range w.nodes {
		w.nodes[j].Expanded = open
	}
}

func (w *workspaceDemo) frame(ui *goi.UI) {
	station := []goi.MenuItem{
		{Label: "Monitor signal", Checkable: true, Checked: w.monitor, OnToggle: func(on bool) { w.monitor = on }},
		{Label: "Gain presets", Submenu: []goi.MenuItem{
			{Label: "Quiet · 25%", Action: func() { w.gain = 25 }},
			{Label: "Normal · 60%", Action: func() { w.gain = 60 }},
			{Label: "Boost · 90%", Action: func() { w.gain = 90 }},
		}},
		{Label: "Reset receiver", Action: func() { w.gain, w.monitor = 60, true }},
	}
	ui.MenuBar("workspace-menu", []goi.MenuItem{
		{Label: "Receiver", Submenu: station},
		{Label: "View", Submenu: []goi.MenuItem{
			{Label: "Expand all", Action: func() { w.expand(true) }},
			{Label: "Collapse all", Action: func() { w.expand(false); w.selected = "" }},
			{Label: "Reset divider", Action: func() { w.ratio = 0.36 }},
		}},
	})
	browser, settings := ui, ui
	height := 8 * ui.Theme.Height
	if ui.Width >= 600 {
		panes := ui.Splitter("divider", &w.ratio, height+ui.Theme.Height+ui.Theme.Gap, goi.SplitterOptions{MinLeft: 170, MinRight: 270})
		browser, settings = panes[0], panes[1]
		ui.Tooltip("divider", "Drag or use Left and Right to resize")
	}
	heading(browser, "Station tree")
	browser.TreeView("locations", w.nodes, &w.selected, height, goi.TreeStyle{ShowGuides: true, Indent: 20, GuideColor: ui.Theme.Muted})
	settings.GroupBox("Receiver settings", func(body *goi.UI) {
		body.Toggle("monitor", "Monitor signal", &w.monitor, goi.ToggleStyle{Leading: true})
		body.Label("Gain")
		body.NumberField("gain", &w.gain, 0, 100, goi.NumberFieldOptions{Step: 5, Suffix: "%"})
		body.Progress(float32(w.gain) / 100)
	})
	settings.GroupBox("Output", func(body *goi.UI) {
		name := w.selected
		if name == "" {
			name = "Select a location"
		}
		status := "Muted"
		if w.monitor {
			status = fmt.Sprintf("%d%%", w.gain)
		}
		if body.Button("output", name+"   /   "+status) {
			w.monitor = !w.monitor
		}
		body.ContextMenu("output", station)
		body.Label("Click to mute or right-click for presets.")
	})
	ui.Label("Drag the divider to resize panes. Use View to expand the tree.")
}
