package goi

import "golang.org/x/image/font/opentype"

// Typeface holds a parsed application font. Share it across frames and
// windows; each renderer owns its own glyph cache.
type Typeface struct {
	Name  string
	font  *opentype.Font
	stack *fontStack
}

// NewTypeface parses a single OpenType or TrueType face. Keep data immutable.
func NewTypeface(name string, data []byte) (*Typeface, error) {
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}
	return &Typeface{Name: name, font: f}, nil
}

// FontPicker selects an index into an application-provided list. A nil
// entry uses the window font. The current face previews its own name.
func (u *UI) FontPicker(id string, faces []*Typeface, selected *int) bool {
	labels := make([]string, len(faces))
	for j, f := range faces {
		labels[j] = "Window font"
		if f != nil {
			labels[j] = f.Name
		}
	}
	t := u.Theme
	if *selected >= 0 && *selected < len(faces) {
		t.Typeface = faces[*selected]
	}
	open := u.input.popup != nil && u.input.popup.owner == u.widgetID(id)
	before := *selected
	u.WithTheme(t, func(v *UI) {
		v.Select(id, "Choose font", labels, selected, &open, SelectOptions{Mode: SelectPopup, Searchable: true, MaxVisibleItems: 8})
	})
	return *selected != before
}
