package layerdemo

import (
	"image"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/icons"
	"github.com/loissascha/goi/layer"
)

func Dock(o layer.Options, activate func(string)) (layer.Options, func(*goi.UI)) {
	o.Anchor = layer.AnchorBottom
	o.Width, o.Height, o.ExclusiveZone = 284, 76, 76
	o.Transparent = true
	o.NativeTooltips = true
	o.TooltipPlacement = layer.Placement{Side: layer.Above, Offset: image.Pt(0, -16)}
	o.InputRegion = layer.RoundedRegion(image.Rect(8, 8, 276, 68), 18)
	names := [...]icons.Name{icons.Home, icons.Folder, icons.Search, icons.Settings, icons.Close}
	labels := [len(names)]string{"Home", "Files", "Search", "Settings", "Close"}
	set := icons.System()
	items := make([]*goi.Icon, len(names))
	for i, name := range names {
		items[i] = set.Lookup(name, 48)
	}
	selected := 0
	var zoom [len(names)]goi.Animation
	var hover [len(names)]bool
	return o, func(u *goi.UI) {
		u.Panel(goi.PanelStyle{Radius: 18, Padding: 8, MinHeight: 60, Shadow: u.Theme.Elevation(1)}, func(p *goi.UI) {
			for i, col := range p.Columns(len(items)) {
				style := col.GhostButton()
				if i == selected {
					style = col.PrimaryButton()
				}
				var target float32
				if hover[i] {
					target = 1
				}
				style.IconSize = 24 + 8*col.Animate(&zoom[i], target, 150*time.Millisecond)
				id := labels[i]
				if col.IconButton(id, items[i], "", style) {
					if names[i] == icons.Close {
						u.Close()
					} else {
						selected = i
						if activate != nil {
							activate(id)
						}
					}
				}
				col.Describe(id, goi.Accessible{Name: id})
				col.Tooltip(id, id, goi.TooltipOptions{Delay: 650 * time.Millisecond})
				if over := col.Hovered(id); over != hover[i] {
					hover[i] = over
					col.RequestRedraw()
				}
				if i == 1 {
					col.Badge(id, "")
				}
			}
		})
	}
}
