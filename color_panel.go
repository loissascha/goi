package goi

type colorPanel struct {
	owner, modal string
	original     pickerColor
	box          Rect
	cancel, done bool
}

// Lay out and consume input now so callers observe the new color immediately.
// Only painting and the replacement of the window's hit targets are deferred.
func (u *UI) colorOverlay(id, key string, anchor Rect, p *pickerState, o ColorPickerOptions, open bool) {
	i := u.input
	if open && u.canFocus() {
		i.resetKeyboard()
		i.popup = nil
		i.colorPanel = &colorPanel{owner: key, modal: i.modalID, original: p.pickerColor}
		i.focus = key + "/editor/plane"
		u.editEvent(key, editStarted)
	}
	panel := i.colorPanel
	if panel == nil || panel.owner != key {
		return
	}
	if !panel.cancel {
		u.layoutColorPanel(id, anchor, p, o, panel)
	}
	if panel.done || panel.cancel {
		if panel.cancel {
			p.pickerColor = panel.original
			u.editEvent(key, editCanceled)
		} else {
			u.editEvent(key, editCommitted)
		}
		p.drag = ""
		i.cancelDrag()
		i.colorPanel = nil
		i.focus = key
		u.drawColorPanel = nil
	}
}

func (u *UI) layoutColorPanel(id string, anchor Rect, p *pickerState, o ColorPickerOptions, panel *colorPanel) {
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
	overflow := h > u.Height
	h = min(h, u.Height)
	x := max(0, min(anchor.X, u.windowWidth-w))
	y := anchor.Y + anchor.H + 4
	if y+h > u.Height && anchor.Y >= h+4 {
		y = anchor.Y - h - 4
	}
	y = max(0, min(y, u.Height-h))
	panel.box = Rect{X: x, Y: y, W: w, H: h}
	body := u.child(x+pad, y+pad, max(0, w-2*pad), y+h-pad, nil)
	pending, targets, views := u.pending, u.targets, u.views
	u.pending, u.targets, u.views = []func(){}, nil, nil
	u.inColorPanel = true
	body.fill(panel.box, u.Theme.Background)
	body.border(panel.box, 0, 1, u.Theme.Muted)
	body.ScrollArea(id+"/panel", max(0, h-2*pad), nil, func(v *UI) {
		// Reserve the gutter before the first measurement so a press on
		// the newly opened wheel uses the same center on the next frame.
		if overflow {
			v.w = max(0, min(v.w, body.w-v.view.bar.Width))
			v.Width = v.w
		}
		v.colorEditor(id, p, o)
		if v.Button(id+"/done", "Done") {
			panel.done = true
		}
	})
	draws, controls, areas := u.pending, u.targets, u.views
	u.pending, u.targets, u.views = pending, targets, views
	u.inColorPanel = false
	u.drawColorPanel = func() {
		for _, v := range u.views {
			v.disabled = true
		}
		u.targets, u.views = controls, append(u.views, areas...)
		for _, draw := range draws {
			draw()
		}
	}
}
