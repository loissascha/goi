package goi

import "fmt"

type formState struct {
	group                   uint32
	button, enabled, submit bool
}

// Form lays out controls without adding spacing or changing their IDs.
// It returns true once after layout if the enabled SubmitButton was activated
// or an editable TextField in this form received Enter. A missing or disabled
// SubmitButton prevents submission. Nested forms are independent.
func (u *UI) Form(id string, layout func(*UI)) bool {
	if !u.valid() || !u.reserve(u.widgetID(id)) {
		return false
	}
	// Each successful reservation grows seen. Only targets in this frame
	// compare group numbers; no per-window form registry is needed.
	f := formState{group: uint32(len(u.seen))}
	u.WithTheme(u.Theme, func(body *UI) {
		body.form = &f
		layout(body)
	})
	return f.enabled && f.submit
}

// SubmitButton draws the single default button of the enclosing Form.
// Handle the result of Form for both button and keyboard submission.
func (u *UI) SubmitButton(id, label string, style ...ButtonStyle) {
	if !u.valid() {
		return
	}
	f := u.form
	if f == nil || f.button {
		u.check(fmt.Errorf("goi: SubmitButton %q requires a form with no other submit button", id))
		return
	}
	f.button, f.enabled = true, u.canFocus()
	if u.Button(id, label, style...) {
		f.submit = true
	}
}

// Use the last drawn targets just like Tab. Next skips ordinary buttons,
// read-only fields and other forms and never wraps.
func (s *windowState) formNext() (bool, string) {
	if s.remoteFocus || s.popup != nil || s.focus == "" {
		return false, ""
	}
	var group uint32
	for j := range s.targets {
		t := &s.targets[j]
		if t.id == s.focus {
			group = t.form
			if group == 0 {
				break
			}
		} else if group != 0 && t.form == group && !t.skipTab {
			return true, t.id
		}
	}
	return group != 0, ""
}

func (s *windowState) formFields() (bool, bool) {
	inForm, next := s.formNext()
	return inForm, next != ""
}

func (s *windowState) nextField(height float32) {
	if _, next := s.formNext(); next != "" {
		s.textClicks = clickSequence{}
		s.tabResume = ""
		s.focus = next
		s.revealFocus(height)
	}
}
