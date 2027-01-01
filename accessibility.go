package goi

// AccessibilityOptions applies to the whole frame, including deferred
// dialogs and popovers. Applications own these preferences.
type AccessibilityOptions struct {
	AlwaysShowFocus bool // Also outline controls focused with the pointer.
	ReducedMotion   bool // Keep activity indicators still and skip UI.Animate and horizontal collection transitions.
}

// SetAccessibility sets the current frame's preferences. Call before layout.
func (u *UI) SetAccessibility(o AccessibilityOptions) {
	if u.valid() {
		u.accessibility = o
	}
}

// Accessibility returns the frame's preferences for custom components.
func (u *UI) Accessibility() AccessibilityOptions { return u.accessibility }

// HighContrast returns a dark theme with bright text, yellow accents and
// outlined controls. It uses the same dimensions as Dark and Light.
func HighContrast() Theme {
	t := Dark()
	t.Background = Color{A: 255}
	t.Surface = Color{R: 20, G: 20, B: 20, A: 255}
	t.Hover = Color{R: 46, G: 46, B: 46, A: 255}
	t.Text = Color{R: 255, G: 255, B: 255, A: 255}
	t.Muted = Color{R: 204, G: 204, B: 204, A: 255}
	t.Accent = Color{R: 255, G: 230, B: 40, A: 255}
	t.OnAccent = t.Background
	t.Danger = Color{R: 255, G: 146, B: 146, A: 255}
	t.Styles = &WidgetStyles{
		Surface:   SurfaceStyle{BorderColor: t.Muted, BorderWidth: 1},
		TextField: TextFieldStyle{Selection: Color{R: 0, G: 60, B: 140, A: 255}},
	}
	return t
}

// Paint above completed controls, including canvases and deferred panels.
// Only the active layer's targets remain at this point. Use two contrasting
// strokes so the indicator survives both light and dark application content.
func (u *UI) drawFocusRing() {
	i := u.input
	if !i.remoteFocus || i.remoteTabID != i.focus {
		i.remoteTabID = ""
	}
	if i.focus == "" || !(i.keyboardFocus || u.accessibility.AlwaysShowFocus) {
		return
	}
	for j := range u.targets {
		t := &u.targets[j]
		if t.id != i.focus {
			continue
		}
		b := intersectRect(t.box, Rect{W: u.windowWidth, H: u.Height})
		if t.tabs != nil && len(t.tabs) == 0 {
			return
		}
		if len(t.tabs) > 0 {
			tab := t.tabs[i.tabPosition(*t)]
			if i.remoteFocus {
				i.remoteTabID, i.remoteTabIndex = t.id, tab.index
			}
			b = intersectRect(b, tab.box)
		}
		if b.W < 4 || b.H < 4 {
			return
		}
		if t.keyboardFocus != FocusDefault && !u.accessibility.AlwaysShowFocus {
			u.drawFocusMark(b, t.keyboardFocus)
			return
		}
		w := min(2, min(b.W, b.H)/6)
		u.border(b, 0, w, Color{R: 255, G: 255, B: 255, A: 255})
		b.X += w
		b.Y += w
		b.W -= 2 * w
		b.H -= 2 * w
		u.border(b, 0, w, Color{A: 255})
		return
	}
}
