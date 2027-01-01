package goi

import (
	"slices"
	"time"
)

type Tab struct {
	Label    string
	Icon     *Icon
	Width    ColumnSize
	Disabled bool
}

type TabsStyle struct {
	// Tabs and TabItems apply these to the individual keyboard or D-pad target.
	FocusBackground                                 Paint
	FocusText                                       Color
	KeyboardFocus                                   FocusIndicator
	Background, SelectedBackground, HoverBackground Paint
	Text, SelectedText, HoverText, IndicatorColor   Color
	IndicatorWidth, Height, Padding, Radius, Gap    float32
	Align                                           TextAlign
	ContentWidth                                    bool
}

// Tabs draws one focusable tab strip and reports a change of selection.
// Render the selected page after calling Tabs. Keyboard arrows select and wrap.
// D-pad Left/Right browse without wrapping; Select activates the focused tab.
func (u *UI) Tabs(id string, labels []string, selected *int, style ...TabsStyle) bool {
	tabs := make([]Tab, len(labels))
	for i, label := range labels {
		tabs[i].Label = label
	}
	return u.TabItems(id, tabs, selected, style...)
}

// TabItems accepts icons, explicit widths and disabled tabs.
func (u *UI) TabItems(id string, tabs []Tab, selected *int, style ...TabsStyle) bool {
	id = u.widgetID(id)
	n := len(tabs)
	if n == 0 {
		return false
	}
	s := styled(u.styles().Tabs, style)
	b := u.nextRow(positive(s.Height, u.Theme.Height))
	node := u.semanticControl(id, "tabs", "", b)
	if _, ok := u.registerControl(id, b, false); !ok {
		return false
	}
	p := paintOr(s.Background, Solid(u.Theme.Surface))
	if s.Background.kind == 0 && s.HoverBackground.kind == 0 && contains(u.visible(b), u.input.x, u.input.y) {
		p = Solid(u.Theme.Hover)
	}
	r := dimension(s.Radius, u.Theme.Radius)
	u.paintBox(b, p, r)
	pad := dimension(s.Padding, 4)
	var natural naturalTracks
	cols := make([]TableColumn, n)
	for i, t := range tabs {
		cols[i].Width = u.labelColumn(&natural, t.Width, t.Icon, t.Label, b.H, pad, s.ContentWidth)
	}
	u.prefer(natural.width(n, max(0, s.Gap)))
	gap := min(max(0, s.Gap), b.W/float32(n))
	area := b
	area.W -= gap * float32(n-1)
	cells := tableCells(area, cols, pad)
	for i := range cells {
		cells[i].x += gap * float32(i)
		cells[i].x = u.rowX(b, cells[i].x, cells[i].width)
	}
	before := *selected
	find := func(start, delta int) int {
		for range n {
			start = (start + n) % n
			if !tabs[start].Disabled {
				return start
			}
			start += delta
		}
		return -1
	}
	*selected = find(min(n-1, max(0, before)), 1)
	for _, e := range u.input.actions[id] {
		if !e.dpad && u.input.remoteTabID == id && (e.click || e.key != keyNone) {
			u.input.remoteTabID = ""
		}
		switch {
		case e.dpad && e.key == keyEnter:
			if j := e.tabIndex; j >= 0 && j < n && !tabs[j].Disabled {
				*selected = j
			}
		case e.click && contains(b, e.x, e.y):
			for j, c := range cells {
				if !tabs[j].Disabled && e.x >= c.x && e.x < c.x+c.width {
					*selected = j
					break
				}
			}
		case e.key == keyLeft || e.key == keyRight:
			step := 1
			if (e.key == keyLeft) != (u.Direction == RightToLeft) {
				step = -1
			}
			*selected = find(*selected+step, step)
		case e.key == keyHome:
			*selected = find(0, 1)
		case e.key == keyEnd:
			*selected = find(n-1, -1)
		}
	}
	if node != nil && *selected >= 0 {
		node.Value = tabs[*selected].Label
	}
	if s.Align == AlignDefault {
		s.Align = AlignCenter
	}
	focused := -1
	if !u.disabled {
		t := &u.targets[len(u.targets)-1]
		t.skipTab = t.skipTab || *selected < 0
		t.keyboardFocus = s.KeyboardFocus
		t.tabs = make([]remoteTab, 0, n)
		for j, item := range tabs {
			if item.Disabled {
				continue
			}
			// Leave room for the active page's underline below the focus mark.
			box := Rect{X: cells[j].x, Y: b.Y, W: cells[j].width, H: b.H}
			box.H -= min(b.H/3, dimension(s.IndicatorWidth, 3))
			t.tabs = append(t.tabs, remoteTab{index: j, box: box, selected: j == *selected})
		}
		if u.Direction == RightToLeft {
			slices.Reverse(t.tabs)
		}
		if u.input.focus == id && u.input.keyboardFocus && len(t.tabs) > 0 {
			focused = t.tabs[u.input.tabPosition(*t)].index
		}
	}
	for j, item := range tabs {
		tab := Rect{X: cells[j].x, Y: b.Y, W: cells[j].width, H: b.H}
		c := colorOr(s.Text, u.Theme.Muted)
		var background Paint
		if j == *selected {
			c = colorOr(s.SelectedText, u.Theme.Text)
			background = s.SelectedBackground
		}
		if j == focused {
			background = paintOr(s.FocusBackground, background)
			c = colorOr(s.FocusText, c)
		} else if !item.Disabled && j != *selected && contains(u.visible(tab), u.input.x, u.input.y) {
			background = s.HoverBackground
			c = colorOr(s.HoverText, u.Theme.Accent)
		}
		u.paintBox(tab, background, r)
		if j == *selected {
			h := min(tab.H, dimension(s.IndicatorWidth, 3))
			u.fill(Rect{X: tab.X + 3, Y: tab.Y + tab.H - h, W: tab.W - 6, H: h}, colorOr(s.IndicatorColor, u.Theme.Accent))
		}
		if item.Disabled {
			c = u.Theme.disabledColor()
		}
		u.iconLabel(cells[j].bounds(tab), item.Icon, item.Label, LabelStyle{Text: c, Align: s.Align, Ellipsis: true})
	}
	u.focusMark(id, b)
	return u.markChanged(id, *selected != before)
}

// Tooltip attaches help to an interactive widget already
// declared in this frame. It draws above the page after a short hover.
func (u *UI) Tooltip(id, text string, options ...TooltipOptions) {
	id = u.widgetID(id)
	if !u.valid() {
		return
	}
	for j := len(u.targets) - 1; j >= 0; j-- {
		t := u.targets[j]
		if t.id == id {
			if contains(t.box, u.input.x, u.input.y) {
				u.tipAnchor = intersectRect(t.box, Rect{W: u.windowWidth, H: u.Height})
				u.tipID, u.tipText = id, text
				u.tipOptions = option(options)
				u.tipTheme = u.Theme
			}
			return
		}
	}
}

// TooltipInfo describes a delayed tooltip in logical window coordinates.
// An empty Text dismisses the previous tooltip.
type TooltipInfo struct {
	Text    string
	Anchor  Rect
	Width   float32
	Theme   Theme
	Options TooltipOptions
}

// SetTooltipPresenter installs a frame-local presentation hook. Return true
// to replace the inline tooltip. The hook runs after layout, including on
// frames with no visible tooltip, so a host can dismiss its old surface.
func (u *UI) SetTooltipPresenter(fn func(TooltipInfo) bool) {
	if u.valid() {
		u.presentTip = fn
	}
}

func (u *UI) drawTooltip() {
	s := u.window
	if u.tipID != "" && (s.capture != "" || s.scrollDrag != "" || s.hit(s.x, s.y) != u.tipID) {
		u.tipID = ""
	}
	if s.hoverID != u.tipID || u.tipID != "" && (s.x != s.hoverX || s.y != s.hoverY) {
		s.hoverX, s.hoverY = s.x, s.y
		s.hoverID, s.hoverSince = u.tipID, u.Now()
	}
	o := u.tipOptions
	if o.Delay == 0 {
		o.Delay = 450 * time.Millisecond
	}
	if u.tipID == "" || u.Now().Sub(s.hoverSince) < o.Delay {
		if u.presentTip != nil {
			u.presentTip(TooltipInfo{})
		}
		if u.tipID != "" && s.onDemand {
			u.RequestRedrawAt(s.hoverSince.Add(o.Delay))
		}
		return
	}
	local := *u
	u = &local
	u.Theme = u.tipTheme
	pad := dimension(o.Padding, 10)
	if u.presentTip != nil {
		width := u.typeface().width(u.tipText, u.scale) + 2*pad + 4
		if u.presentTip(TooltipInfo{Text: u.tipText, Anchor: u.tipAnchor, Width: width, Theme: u.Theme, Options: o}) {
			return
		}
	}
	w := min(u.Width, positive(o.MaxWidth, u.Width), u.typeface().width(u.tipText, u.scale)+2*pad+4)
	lines := u.wrap(u.tipText, max(1, w-2*pad))
	h := u.Theme.Height * float32(len(lines))
	y := s.y + 18
	if y+h > u.Height {
		y = max(0, s.y-h-8)
	}
	b := Rect{X: min(s.x, u.Width-w), Y: y, W: w, H: h}
	u.paintBox(b, paintOr(o.Background, Solid(u.Theme.Text)), dimension(o.Radius, u.Theme.Radius))
	b.H = u.Theme.Height
	for _, l := range lines {
		u.label(inset(b, pad), u.tipText[l.start:l.end], colorOr(o.Text, u.Theme.Background), 0)
		b.Y += b.H
	}
}

// DrawTooltip draws a single-line tooltip in the supplied bounds, using
// the same colors, padding and corner radius as an inline tooltip.
func (u *UI) DrawTooltip(info TooltipInfo, b Rect) error {
	o, t := info.Options, info.Theme
	if err := u.DrawPaint(paintOr(o.Background, Solid(t.Text)), b, dimension(o.Radius, t.Radius)); err != nil {
		return err
	}
	return u.DrawText(info.Text, inset(b, dimension(o.Padding, 10)), LabelStyle{Text: colorOr(o.Text, t.Background), Align: AlignCenter, Ellipsis: true})
}

type TooltipOptions struct {
	Background                Paint
	Text                      Color
	Radius, Padding, MaxWidth float32
	Delay                     time.Duration
}
