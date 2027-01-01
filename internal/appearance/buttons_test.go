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
		{"left", []Button{Close, Maximize, Minimize}, nil},
		{"right", nil, []Button{Minimize, Maximize, Close}},
		{"close,minimize,maximize:", []Button{Close, Minimize, Maximize}, nil},
		{"close : minimize, maximize", []Button{Close}, []Button{Minimize, Maximize}},
		{":close", nil, []Button{Close}},
		{"", nil, []Button{Minimize, Maximize, Close}},
	} {
		l, err := resolve(tt.value)
		if err != nil || !slices.Equal(l.Left, tt.left) || !slices.Equal(l.Right, tt.right) {
			t.Errorf("%q: %v %v", tt.value, l, err)
		}
	}
	for _, s := range []string{"auto", "top", "close", "close:close", "::", ":", "close,:", "close:menu", "close,,minimize:"} {
		if _, err := resolve(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}
