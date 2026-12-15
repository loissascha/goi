package goi

import "testing"

func TestSVGIconMask(t *testing.T) {
	icon, err := NewSVGIcon([]byte(`<svg viewBox="1 2 20 10"><rect x="1" y="2" width="20" height="10" fill="currentColor"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{20, 40} {
		mask := icon.mask(size)
		for y := range size {
			want := byte(0)
			if y >= size/4 && y < 3*size/4 {
				want = 255
			}
			if got := mask[4*(y*size+size/2)+3]; got != want {
				t.Fatalf("size %d row %d: alpha %d, want %d", size, y, got, want)
			}
		}
	}
}

func TestSVGIconInvalid(t *testing.T) {
	for _, data := range []string{"<svg", `<svg viewBox="0 0 24 24"/>`, `<svg><circle r="1"/></svg>`} {
		if _, err := NewSVGIcon([]byte(data)); err == nil {
			t.Errorf("accepted %q", data)
		}
	}
}
