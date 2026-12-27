package goi

type PopoverOptions struct {
	Width, Height, Padding float32
}

// Popover attaches a scrollable panel to a previously declared control.
// Set *open on activation and clear it inside layout to accept. Escape
// returns true for cancellation; callers own any draft and its rollback.
func (u *UI) Popover(anchor string, open *bool, layout func(*UI), options ...PopoverOptions) bool {
	if !u.valid() || u.inPanel {
		return false
	}
	key := u.widgetID(anchor)
	state := u.State(anchor)
	visible := !state.Disabled && state.Visible.W > 0 && state.Visible.H > 0
	existing := u.input.panel
	active := existing != nil && existing.owner == key
	if !visible || !*open {
		*open = false
		if active {
			existing.cancel = !visible
			u.closePanel(existing)
			return existing.cancel
		}
		return false
	}
	p := u.openPanel(key, "", !active, nil)
	if p == nil {
		*open = false
		return false
	}
	if !p.cancel && !p.done {
		o := option(options)
		u.layoutPanel(anchor, p, state.Visible, positive(o.Width, 300), positive(o.Height, 200), dimension(o.Padding, 10), func(body *UI) {
			body.Scope(anchor, layout)
			if !active && u.input.focus == "" {
				u.setFocus(nextTabStop(u.targets, "", false))
				u.focusRequest = u.input.focus
			}
		})
	}
	if p.cancel || p.done || !*open {
		*open = false
		u.closePanel(p)
	}
	return p.cancel
}

// A single anchored panel can own input above a page or a modal. Only its
// state survives across frames. Widgets consume input during layout; deferred
// painting escapes parent clipping without delaying application updates.
type popupPanel struct {
	owner, modal string
	box, anchor  Rect
	cancel, done bool
	state        any
}

func (u *UI) openPanel(key, focus string, open bool, initial any) *popupPanel {
	i := u.input
	if u.disabled || u.inPanel {
		return nil
	}
	if open && u.canFocus() {
		i.resetKeyboard()
		i.popup = nil
		i.panel = &popupPanel{owner: key, modal: i.modalID, state: initial}
		i.focus = focus
		u.editEvent(key, editStarted)
	}
	if i.panel != nil && i.panel.owner == key {
		return i.panel
	}
	return nil
}

func (u *UI) closePanel(p *popupPanel) {
	if p.cancel {
		u.editEvent(p.owner, editCanceled)
	} else {
		u.editEvent(p.owner, editCommitted)
	}
	u.input.cancelDrag()
	u.input.panel = nil
	u.input.focus = p.owner
	u.drawPanel = nil
	u.RequestRedraw()
}

func (u *UI) layoutPanel(id string, p *popupPanel, anchor Rect, w, h, pad float32, layout func(*UI)) {
	w = min(w, u.windowWidth)
	limit := u.Height
	below, above := anchor.Y+anchor.H+4, anchor.Y-4
	if p.anchor.W > 0 {
		limit = max(0, max(above, u.Height-below))
	}
	overflow := h > limit
	h = min(h, limit)
	pad = min(pad, w/2, h/2)
	x := max(0, min(anchor.X, u.windowWidth-w))
	y := below
	if y+h > u.Height && above >= h {
		y = above - h
	}
	y = max(0, min(y, u.Height-h))
	p.box = Rect{X: x, Y: y, W: w, H: h}
	body := u.child(x+pad, y+pad, max(0, w-2*pad), y+h-pad, nil)
	pending, targets, views := u.pending, u.targets, u.views
	page := u.semantics
	if page != nil {
		u.semantics = &semanticFrame{request: page.request}
	}
	u.pending, u.targets, u.views = []func(){}, nil, nil
	if p.anchor.W > 0 {
		for _, t := range targets {
			if t.id == p.owner {
				u.targets = append(u.targets, t)
				break
			}
		}
	}
	u.inPanel = true
	body.rounded(p.box, u.Theme.Radius, colorOr(u.Theme.Overlay, u.Theme.Background))
	body.border(p.box, u.Theme.Radius, positive(u.Theme.BorderWidth, 1), u.Theme.borderColor())
	body.ScrollArea(id+"/panel", max(0, h-2*pad), nil, func(v *UI) {
		if v.view.showScrollbar(overflow) {
			v.w = max(0, min(v.w, body.w-v.view.bar.Width))
			v.Width = v.w
		}
		layout(v)
	})
	draws, controls, areas := u.pending, u.targets, u.views
	panel := u.semantics
	u.semantics = page
	u.pending, u.targets, u.views = pending, targets, views
	u.inPanel = false
	u.drawPanel = func() {
		u.semantics = panel
		for _, v := range u.views {
			v.disabled = true
		}
		u.targets, u.views = controls, append(u.views, areas...)
		for _, draw := range draws {
			draw()
		}
	}
}
