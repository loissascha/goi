package goi

// DockSide is the edge a tool returns to when its floating window closes.
type DockSide string

const (
	DockLeft  DockSide = "left"
	DockRight DockSide = "right"
)

// DockPane describes an available tool. IDs must be unique and stable.
// Draw may run in another window. Capture application state, never a UI.
type DockPane struct {
	ID, Title string
	Side      DockSide
	Draw      func(*UI)
}

// DockPlacement records one tool's home edge and last floating size.
type DockPlacement struct {
	ID               string
	Side             DockSide
	Floating, Hidden bool
	Width, Height    int
}

// Bound restored sizes independently of the monitor used to save them.
func (p *DockPlacement) setSize(w, h int) {
	if w <= 0 {
		w = 340
	}
	if h <= 0 {
		h = 460
	}
	p.Width = max(240, min(640, w))
	p.Height = max(180, min(720, h))
}

// DockLayout is application-owned and can be saved with encoding/json.
// Panes are in tab order. The zero value uses each pane's default edge.
type DockLayout struct {
	Panes                       []DockPlacement
	LeftActive, RightActive     string
	LeftFraction, RightFraction float32
}

func (l *DockLayout) find(id string) *DockPlacement {
	for i := range l.Panes {
		if l.Panes[i].ID == id {
			return &l.Panes[i]
		}
	}
	return nil
}

func (l *DockLayout) active(side DockSide) *string {
	if side == DockLeft {
		return &l.LeftActive
	}
	return &l.RightActive
}

// Show reveals an existing tool and selects its tab if docked.
func (l *DockLayout) Show(id string) {
	if p := l.find(id); p != nil {
		p.Hidden = false
		if !p.Floating {
			*l.active(p.Side) = id
		}
	}
}

// Move docks and selects an existing tool at the given edge.
func (l *DockLayout) Move(id string, side DockSide) {
	if p := l.find(id); p != nil && (side == DockLeft || side == DockRight) {
		p.Side, p.Floating = side, false
		l.Show(id)
	}
}

// Reconcile repairs a restored layout against the current tool list. It keeps
// the first occurrence of each known ID and appends newly installed tools.
// Pass false to bring all floating tools back into the main window.
func (l *DockLayout) Reconcile(panes []DockPane, floating bool) {
	defaults := make(map[string]DockSide, len(panes))
	for _, pane := range panes {
		if pane.ID == "" || defaults[pane.ID] != "" {
			continue
		}
		side := pane.Side
		if side != DockLeft {
			side = DockRight
		}
		defaults[pane.ID] = side
	}
	out := l.Panes[:0]
	for _, p := range l.Panes {
		side, ok := defaults[p.ID]
		if !ok {
			continue
		}
		delete(defaults, p.ID)
		if p.Side != DockLeft && p.Side != DockRight {
			p.Side = side
		}
		if !floating || p.Hidden {
			p.Floating = false
		}
		p.setSize(p.Width, p.Height)
		out = append(out, p)
	}
	for _, pane := range panes {
		if side, ok := defaults[pane.ID]; ok {
			p := DockPlacement{ID: pane.ID, Side: side}
			p.setSize(0, 0)
			out = append(out, p)
			delete(defaults, pane.ID)
		}
	}
	l.Panes = out
	for _, side := range []DockSide{DockLeft, DockRight} {
		active := l.active(side)
		if p := l.find(*active); p != nil && p.Side == side && !p.Hidden && !p.Floating {
			continue
		}
		*active = ""
		for _, p := range l.Panes {
			if p.Side == side && !p.Hidden && !p.Floating {
				*active = p.ID
				break
			}
		}
	}
	for _, f := range []*float32{&l.LeftFraction, &l.RightFraction} {
		if !(*f > 0 && *f < 1) {
			*f = .24
		}
	}
}
