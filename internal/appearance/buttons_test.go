package appearance

import (
	"slices"
	"testing"
)

func TestButtonPreference(t *testing.T) {
	for _, tt := range []struct {
		value       string
		left, right []Button
	}{
		{"left", []Button{Close, Minimize, Maximize}, nil},
		{"right", nil, []Button{Minimize, Maximize, Close}},
		{"close,minimize,maximize:", []Button{Close, Minimize, Maximize}, nil},
		{"close : minimize, maximize", []Button{Close}, []Button{Minimize, Maximize}},
		{":close", nil, []Button{Close}},
		{"auto", []Button{Minimize}, []Button{Close}},
		{"", []Button{Minimize}, []Button{Close}},
	} {
		l, err := resolve(tt.value, func() Layout {
			if tt.value != "" && tt.value != "auto" {
				t.Fatal("queried desktop despite explicit layout")
			}
			return Layout{[]Button{Minimize}, []Button{Close}}
		})
		if err != nil || !slices.Equal(l.Left, tt.left) || !slices.Equal(l.Right, tt.right) {
			t.Errorf("%q: %v %v", tt.value, l, err)
		}
	}
	for _, s := range []string{"top", "close", "close:close", "::", ":", "close,:", "close:menu", "close,,minimize:"} {
		if _, err := resolve(s, nil); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}
