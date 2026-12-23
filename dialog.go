package goi

// DialogResult is the choice made this frame.
type DialogResult uint8

const (
	DialogPending DialogResult = iota
	DialogAccepted
	DialogCanceled
)

type DialogOptions struct {
	Title, Message LabelStyle
	Accept, Cancel ButtonStyle
	StackButtons   bool
}

// Dialog draws a message with an accept button and an optional cancel button.
// For a modal prompt, call it instead of the normal UI until it returns a
// choice. It uses ordinary Goi widgets, not a blocking OS window.
func (u *UI) Dialog(id, title, message, accept, cancel string, options ...DialogOptions) DialogResult {
	o := option(options)
	u.Label(title, o.Title)
	u.Separator()
	u.Label(message, o.Message)
	if accept == "" {
		accept = "OK"
	}
	yes, no := u, u
	if cancel != "" && !o.StackButtons && u.Width >= 360 {
		buttons := u.Columns(2)
		yes, no = buttons[0], buttons[1]
	}
	accepted := yes.Button(id+"/accept", accept, o.Accept)
	canceled := cancel != "" && no.Button(id+"/cancel", cancel, o.Cancel)
	if accepted {
		return DialogAccepted
	}
	if canceled {
		return DialogCanceled
	}
	return DialogPending
}

// ModalOptions controls a centered, scrollable overlay. Height includes padding.
type ModalOptions struct {
	Width, Height                float32
	Panel                        PanelStyle
	Backdrop                     Paint
	DismissOutside, KeepOnEscape bool
}

// Modal queues one window-level overlay. The callback runs after the main
// layout, before the frame ends. Use its UI handle for all modal controls.
func (u *UI) Modal(id string, open *bool, o ModalOptions, layout func(*UI)) {
	localID, scope := id, u.scope
	id = u.widgetID(id)
	if !*open || u.disabled || !u.valid() || !u.reserve(id) {
		return
	}
	if u.input.modalID == id && (u.input.dismissOutside && o.DismissOutside || u.input.dismissEscape && !o.KeepOnEscape) {
		*open = false
		return
	}
	theme := u.Theme
	direction := u.Direction
	u.modal = func(root *UI) {
		i := root.input
		opening := i.modalID != id
		if opening {
			i.resetKeyboard()
			i.restoreFocus = i.focus
			i.focus = ""
			i.popup = nil
			i.cancelDrag()
		}
		i.modalID = id
		root.inModal = true
		root.focusRequest = ""
		root.targets = nil
		if root.semantics != nil {
			root.semantics.nodes = nil
		}
		// Keep scroll positions while preventing wheel and thumb interaction
		// with content underneath the overlay.
		for _, v := range root.views {
			v.disabled = true
		}
		root.tipID = ""
		body := *root
		body.modalOpen = open
		body.scope = scope
		body.Theme = theme
		body.Direction = direction
		body.paintBox(Rect{W: root.Width, H: root.Height}, paintOr(o.Backdrop, Solid(Color{A: 120})), 0)
		w, h := min(root.Width, positive(o.Width, 420)), min(root.Height, positive(o.Height, 250))
		body.x, body.y = (root.Width-w)/2, (root.Height-h)/2
		body.bottom = body.y + h
		body.w, body.Width = w, w
		i.modalBox = Rect{X: body.x, Y: body.y, W: w, H: h}
		panel := o.Panel
		panel.Background = paintOr(panel.Background, Solid(colorOr(theme.Overlay, theme.Surface)))
		panel.Radius = dimension(panel.Radius, theme.Radius)
		panel.Padding = dimension(panel.Padding, theme.Padding)
		panel.MinHeight = h
		pad := min(h/2, dimension(panel.PaddingY, panel.Padding))
		panel.PaddingY = pad
		body.Panel(panel, func(p *UI) {
			p.ScrollArea(localID+"/content", h-2*pad, nil, layout)
		})
		if opening && i.focus == "" {
			i.focus = nextTabStop(root.targets, "", false)
			root.focusRequest = i.focus
		}
	}
}

// CloseModal closes the current overlay. Its layout callback is deferred,
// so handle the result inside that callback. The next frame restores focus.
func (u *UI) CloseModal() {
	if u.valid() && u.modalOpen != nil {
		*u.modalOpen = false
	}
}
