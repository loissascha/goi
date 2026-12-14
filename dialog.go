package goi

// DialogResult is the choice made this frame.
type DialogResult uint8

const (
	DialogPending DialogResult = iota
	DialogAccepted
	DialogCanceled
)

// Dialog draws a message with an accept button and an optional cancel button.
// For a modal prompt, call it instead of the normal UI until it returns a
// choice. It uses ordinary Goi widgets, not a blocking OS window.
func (u *UI) Dialog(id, title, message, accept, cancel string) DialogResult {
	u.Label(title)
	u.Separator()
	u.Label(message)
	if accept == "" {
		accept = "OK"
	}
	yes, no := u, u
	if cancel != "" && u.Width >= 360 {
		buttons := u.Columns(2)
		yes, no = buttons[0], buttons[1]
	}
	accepted := yes.Button(id+"/accept", accept)
	canceled := cancel != "" && no.Button(id+"/cancel", cancel)
	if accepted {
		return DialogAccepted
	}
	if canceled {
		return DialogCanceled
	}
	return DialogPending
}
