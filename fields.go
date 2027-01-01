package goi

import (
	"strings"
	"unicode/utf8"
)

// TextFieldStyle is shared by single-line, number and multiline editors.
type TextFieldStyle struct {
	Background, HoverBackground, FocusBackground       Paint
	BorderColor, FocusBorderColor                      Color
	BorderWidth, Radius, Padding, FontSize, CaretWidth float32
	Text, Placeholder, Caret, Selection                Color
	Align                                              TextAlign
}

type TextFieldOptions struct {
	Editor                        *TextEditor // Optional application-owned selection, in UTF-8 bytes.
	Style                         TextFieldStyle
	ReadOnly, Password, Clearable bool
	MaxLength                     int // Unicode code points; zero is unlimited.
	LeadingIcon, TrailingIcon     *Icon
}

type TextAreaOptions struct {
	Scroll              *ScrollState // Optional application-owned vertical scroll and reveal request.
	Spans               []TextSpan   // Sorted, non-overlapping decorations for the input text.
	Editor              *TextEditor  // Optional application-owned selection, in UTF-8 bytes.
	Indent              int          // Positive: Tab indents by this many spaces; Shift+Tab outdents.
	Style               TextFieldStyle
	ReadOnly            bool
	NoWrap, LineNumbers bool
	HideScrollbar       bool
	MaxLength           int
	LineHeight          float32
}

// TextSpan decorates a half-open range of UTF-8 bytes. Zero colors inherit
// the normal text and omit the underline respectively.
type TextSpan struct {
	Start, End      int
	Text, Underline Color
}

type NumberFieldOptions struct {
	DragSpeed      float32 // Positive units per logical pixel adds a drag handle.
	Style          TextFieldStyle
	Step           int
	HideButtons    bool // Always omit steppers. Narrow fields also omit them automatically.
	Prefix, Suffix string
}

type FloatFieldOptions struct {
	DragSpeed      float32 // Positive units per logical pixel adds a drag handle.
	Style          TextFieldStyle
	Step           float32              // default 1
	Precision      int                  // decimal places when unfocused; zero uses shortest representation
	Format         func(float32) string // optional unfocused display override
	HideButtons    bool
	Prefix, Suffix string
}

func (u *UI) field(id string, b Rect, style TextFieldStyle, readOnly bool) (TextFieldStyle, []action) {
	s := styled(u.styles().TextField, []TextFieldStyle{style})
	s.Padding = dimension(s.Padding, 12)
	s.CaretWidth = positive(s.CaretWidth, 1)
	s.Text = colorOr(s.Text, u.Theme.Text)
	s.Placeholder = colorOr(s.Placeholder, u.Theme.Muted)
	s.Caret = colorOr(s.Caret, u.Theme.Accent)
	if s.Selection == (Color{}) {
		s.Selection = u.Theme.Accent
		s.Selection.A = 100
	}
	if u.Theme.Sunken != (Color{}) && u.styles().Surface.Background.kind == 0 {
		s.Background = paintOr(s.Background, Solid(u.Theme.Sunken))
	}
	if u.input.focus == id {
		s.BorderColor = colorOr(s.FocusBorderColor, s.BorderColor)
		if s.FocusBackground.kind != 0 {
			s.Background = s.FocusBackground
			s.HoverBackground = s.FocusBackground
		}
	}
	events, _, _ := u.surface(id, b, !readOnly, SurfaceStyle{Background: s.Background, HoverBackground: s.HoverBackground, BorderColor: s.BorderColor, BorderWidth: s.BorderWidth, Radius: s.Radius})
	if readOnly && !u.disabled && len(u.targets) > 0 && u.targets[len(u.targets)-1].id == id {
		u.targets[len(u.targets)-1].selectable = true
	}
	return s, events
}

func (s *selection) fieldEdit(value *string, e action, copyText func(string) bool, multiline, readOnly bool, limit int) {
	if e.imeRange != nil {
		// Native edits can precede one draw. Resolve each UTF-16 range
		// against the value after all preceding actions have been applied.
		if !readOnly {
			s.anchor = utf16ByteOffset(*value, e.imeRange[0])
			s.cursor = utf16ByteOffset(*value, e.imeRange[1])
			s.clamp(*value)
		}
		return
	}
	if readOnly {
		switch e.key {
		case keyCopy, keyLeft, keyRight, keyWordLeft, keyWordRight, keyHome, keyEnd, keySelectAll:
		default:
			return
		}
	}
	if limit > 0 && e.text != "" {
		lo, hi := min(s.cursor, s.anchor), max(s.cursor, s.anchor)
		left := limit - utf8.RuneCountInString((*value)[:lo]) - utf8.RuneCountInString((*value)[hi:])
		if left <= 0 {
			return
		}
		e.text = cleanText(e.text, multiline)
		for i := range e.text {
			if left == 0 {
				e.text = e.text[:clusterFloor(e.text, i)]
				break
			}
			left--
		}
	}
	s.edit(value, e, copyText, multiline)
}

func fieldText(text string, password bool) string {
	if password {
		return strings.Repeat("•", utf8.RuneCountInString(text))
	}
	return text
}

func (u *UI) fieldOffset(text string, b Rect, align TextAlign) float32 {
	if align != AlignCenter && align != AlignRight {
		return 0
	}
	free := max(0, b.W-u.typeface().width(text, u.scale)-2)
	if align == AlignCenter {
		free /= 2
	}
	return free
}
