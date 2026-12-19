package goi

import "fmt"

// Dock connects a persistent layout to one main window. Set Group to that
// window's WindowGroup to allow floating tools. Keep the Dock at a stable
// address and save only Layout. Renderer selects the floating windows' renderer.
type Dock struct {
	Layout   DockLayout
	Group    *WindowGroup
	Renderer string
	tools    map[string]*dockTool
}

type dockTool struct {
	window        string
	pane          DockPane
	closing       bool
	width, height int
}

// CloseTools requests shutdown of this dock's windows without changing the
// saved placements. Call when accepting the main window's close request.
func (d *Dock) CloseTools() {
	for _, tool := range d.tools {
		tool.closing = true
		d.Group.Close(tool.window)
	}
}

// DockSpace lays out two optional resizable tab groups around a central
// region. Populate the returned region before resuming the parent. Call
// once per frame with the same Dock and the complete list of available tools.
func (u *UI) DockSpace(id string, d *Dock, panes []DockPane, height float32) *UI {
	if !u.valid() {
		return nil
	}
	height = max(0, height)
	row := u.splitVertical(height, Flex(1))[0]
	row.scope += scopeKey(id)
	canFloat := SupportsMultiWindow && d.Group != nil && u.window != nil && u.window.app != nil && u.window.app.group == d.Group
	l := &d.Layout
	l.Reconcile(panes, canFloat)
	byID := make(map[string]DockPane, len(panes))
	for _, pane := range panes {
		if _, ok := byID[pane.ID]; ok {
			continue
		}
		if pane.Title == "" {
			pane.Title = pane.ID
		}
		byID[pane.ID] = pane
	}
	area := row.visible(Rect{X: row.x, Y: row.y, W: row.w, H: height})
	var moveID string
	var destination DockSide
	body := row
	for _, side := range []DockSide{DockLeft, DockRight} {
		var tabs []DocumentTab
		var slots []int
		for i, p := range l.Panes {
			if p.Side != side || p.Hidden || p.Floating {
				continue
			}
			tabs = append(tabs, DocumentTab{ID: p.ID, Label: byID[p.ID].Title, NoClose: true})
			slots = append(slots, i)
		}
		if len(tabs) == 0 {
			continue
		}
		fraction := &l.RightFraction
		minContent := float32(240)
		if side == DockLeft {
			fraction = &l.LeftFraction
			if l.RightActive != "" {
				minContent += 220
			}
		}
		state := SidebarState{Fraction: *fraction}
		var bar *UI
		body, bar = body.Sidebar(string(side), &state, height, SidebarOptions{Left: side == DockLeft, DefaultFraction: .24, MinSidebar: 210, MinContent: minContent})
		*fraction = state.Fraction
		bar.scope += scopeKey(string(side))
		active := l.active(side)
		target := dockTarget(area, side, canFloat)
		result := bar.documentTabs("tabs", tabs, active, DocumentTabsOptions{MinWidth: 92}, func(id string, x, y float32) {
			if contains(target.edge, x, y) {
				moveID, destination = id, target.side
			}
			if contains(target.center, x, y) {
				l.find(id).Floating = true
			}
		})
		if !bar.disabled && len(bar.targets) > 0 && bar.input.capture == bar.widgetID("tabs") {
			strip := bar.targets[len(bar.targets)-1].documents
			if strip != nil && strip.pressed != "" && !strip.closing && !contains(bar.State("tabs").Bounds, bar.input.x, bar.input.y) {
				u.dockPreview = func() { target.preview(row) }
			}
		}
		if result.Reordered {
			order := make([]DockPlacement, len(tabs))
			for i, tab := range tabs {
				order[i] = *l.find(tab.ID)
			}
			for i, slot := range slots {
				l.Panes[slot] = order[i]
			}
		}
		help := "Drag to reorder or move to the opposite edge"
		if canFloat {
			help += ". Drop in the center to float."
		}
		bar.Tooltip("tabs", help)
		p := l.find(*active)
		if p == nil {
			continue
		}
		other := DockLeft
		label := "Left"
		if side == DockLeft {
			other, label = DockRight, "Right"
		}
		n := 2
		if canFloat {
			n++
		}
		buttons := bar.Columns(n)
		if buttons[0].Button("move", label) {
			moveID, destination = p.ID, other
		}
		if canFloat && buttons[1].Button("float", "Float") {
			p.Floating = true
		}
		if buttons[n-1].Button("hide", "Hide") {
			p.Hidden = true
		}
		if p.Floating || p.Hidden {
			u.RequestRedraw()
			continue
		}
		drawDockPane(bar, byID[p.ID])
	}
	// Defer cross-edge moves until both stacks have consumed their input.
	if moveID != "" {
		l.Move(moveID, destination)
		u.RequestRedraw()
	}
	if canFloat {
		d.syncTools(byID, u.Theme)
	}
	body.scope += scopeKey("center")
	return body
}

type dockZones struct {
	edge, center Rect
	side         DockSide
}

func dockTarget(area Rect, from DockSide, canFloat bool) dockZones {
	z := dockZones{edge: area, side: DockLeft}
	z.edge.W *= .3
	if from == DockLeft {
		z.side = DockRight
		z.edge.X += .7 * area.W
	}
	if canFloat {
		z.center = Rect{X: area.X + .34*area.W, Y: area.Y + .2*area.H, W: .32 * area.W, H: .6 * area.H}
	}
	return z
}

func (z dockZones) preview(u *UI) {
	draw := func(b Rect, label string) {
		c := u.Theme.Accent
		c.A = 52
		if contains(b, u.input.x, u.input.y) {
			c.A = 120
		}
		u.fill(b, c)
		h := min(u.Theme.Height, b.H)
		box := Rect{X: b.X, Y: b.Y + (b.H-h)/2, W: b.W, H: h}
		u.fill(box, u.Theme.Surface)
		u.alignedLabel(box, label, u.Theme.Text, AlignCenter)
	}
	draw(z.edge, "Dock "+string(z.side))
	if z.center.W > 0 {
		draw(z.center, "Float")
	}
}

func drawDockPane(u *UI, pane DockPane) {
	if pane.Draw != nil {
		u.Scope(pane.ID, func(v *UI) {
			v.ScrollArea("content", v.AvailableHeight(), nil, func(body *UI) {
				body.Scope("pane", pane.Draw)
			})
		})
	}
}

func (d *Dock) syncTools(panes map[string]DockPane, theme Theme) {
	for id, t := range d.tools {
		if !d.Group.IsOpen(t.window) {
			delete(d.tools, id)
			continue
		}
		p := d.Layout.find(id)
		if p == nil || !p.Floating || p.Width != t.width || p.Height != t.height {
			if !t.closing {
				t.closing = true
				d.Group.Close(t.window)
			}
		} else {
			t.pane = panes[id]
		}
	}
	for i := range d.Layout.Panes {
		p := &d.Layout.Panes[i]
		if !p.Floating || d.tools[p.ID] != nil {
			continue
		}
		if d.tools == nil {
			d.tools = make(map[string]*dockTool)
		}
		id := p.ID
		// Different host windows can use identical widget and pane IDs.
		t := &dockTool{window: fmt.Sprintf("\x00dock:%p:%s", d, id), pane: panes[id], width: p.Width, height: p.Height}
		o := Options{Title: t.pane.Title, Width: p.Width, Height: p.Height, MinWidth: 240, MinHeight: 180, Renderer: d.Renderer, Theme: &theme}
		o.OnCloseRequest = func() bool {
			// A native close returns the tool to its original edge. A layout
			// replacement or host shutdown already chose the destination.
			if current := d.Layout.find(id); !t.closing && current != nil && current.Floating {
				d.Layout.Move(id, current.Side)
			}
			return true
		}
		if d.Group.Open(t.window, o, func(u *UI) { d.drawTool(u, t) }) {
			d.tools[id] = t
		} else {
			d.Layout.Move(id, p.Side)
		}
	}
}

func (d *Dock) drawTool(u *UI, t *dockTool) {
	p := d.Layout.find(t.pane.ID)
	if t.closing || p == nil || !p.Floating {
		u.ConfirmClose()
		return
	}
	u.Window().SetTitle(t.pane.Title)
	if state := u.Window().State(); !state.Maximized && !state.Fullscreen && p.Width == t.width && p.Height == t.height {
		p.setSize(int(u.Width+.5), int(u.Height+.5))
		t.width, t.height = p.Width, p.Height
	}
	buttons := u.Columns(3)
	if buttons[0].Button("left", "Dock left") {
		d.Layout.Move(p.ID, DockLeft)
	}
	if buttons[1].Button("right", "Dock right") {
		d.Layout.Move(p.ID, DockRight)
	}
	if buttons[2].Button("hide", "Hide") {
		p.Hidden, p.Floating = true, false
	}
	if !p.Floating {
		u.ConfirmClose()
		return
	}
	drawDockPane(u, t.pane)
}
