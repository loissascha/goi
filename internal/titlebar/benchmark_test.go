//go:build !sdl3

package titlebar

import "testing"

func BenchmarkButtonLayout(b *testing.B) {
	bar, _, err := New(Style{Height: 40, Padding: 8, ButtonWidth: 32, ButtonHeight: 28, ButtonGap: 4, Right: []Button{MinimizeButton, MaximizeButton, CloseButton}}, 1, 500)
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		bar.Layout(640, 40, true, false)
	}
}
