package goi

// Lay out and consume input now so callers observe the new color immediately.
// Only painting and the replacement of the window's hit targets are deferred.
func (u *UI) colorOverlay(id, key string, anchor Rect, p *pickerState, o ColorPickerOptions, open bool) {
	panel := u.openPanel(key, key+"/editor/plane", open, p.pickerColor)
	if panel == nil {
		return
	}
	if !panel.cancel {
		u.layoutColorPanel(id, anchor, p, o, panel)
	}
	if panel.done || panel.cancel {
		if panel.cancel {
			p.pickerColor = panel.state.(pickerColor)
		}
		p.drag = ""
		u.closePanel(panel)
	}
}

func (u *UI) layoutColorPanel(id string, anchor Rect, p *pickerState, o ColorPickerOptions, panel *popupPanel) {
	const pad = 12
	side := positive(o.PickerSize, 200)
	w := min(u.windowWidth, max(320, side+32+2*pad))
	rows := 4
	if !o.HideAlpha {
		rows++
	}
	h := side + 2*pad + float32(rows)*(u.Theme.Height+u.Theme.Gap)
	if len(o.Palette) > 0 {
		n := max(1, int((w-2*pad+4)/34))
		h += float32((len(o.Palette)+n-1)/n) * (28 + u.Theme.Gap)
	}
	u.layoutPanel(id, panel, anchor, w, h, pad, func(v *UI) {
		v.colorEditor(id, p, o)
		if v.Button(id+"/done", "Done") {
			panel.done = true
		}
	})
}
