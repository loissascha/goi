//go:build !sdl3

package goi

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestAreaFocusRevealsUnchangedCaret(t *testing.T) {
	text := strings.Repeat("here\n", 100)
	request := true
	s, draw := widgetFrames(t, func(u *UI) {
		if request {
			u.Focus("body")
		}
		u.TextArea("body", "", &text, 120)
	})
	request = false
	s.views[0].offset = 0
	draw()
	if s.views[0].offset != 0 {
		t.Fatal("scroll reset without a request")
	}
	request = true
	draw()
	if v := s.views[0]; v.offset == 0 || v.offset != v.limit {
		t.Fatal("focus did not reveal the caret")
	}
}

func TestAreaReflowMatchesFreshLayout(t *testing.T) {
	text := strings.Repeat("WéAV words and spaces here\n\n", 30)
	o := TextAreaOptions{LineNumbers: true}
	s, draw := widgetFrames(t, func(u *UI) {
		u.TextArea("body", "", &text, 125, o)
		// Compare the reused layout with a fresh one, including the gutter.
		u.TextArea("fresh", "", &text, 125, o)
	})
	rng := rand.New(rand.NewPCG(4, 5))
	for i := range 300 {
		rs := []rune(text)
		at := rng.IntN(len(rs) + 1)
		end := min(len(rs), at+rng.IntN(10))
		insert := []string{"", "\n", "\n\n", "ç", "a b c d", "山", strings.Repeat("wide ", 21)}
		text = string(rs[:at]) + insert[rng.IntN(len(insert))] + string(rs[end:])
		if i%50 == 0 {
			o.NoWrap = !o.NoWrap
		}
		if i%37 == 0 {
			o.Style.Padding = float32(rng.IntN(14) + 1)
		}
		if i%63 == 0 {
			text = "é\n"
		}
		s.views[1].textLayout = nil
		draw()
		got, want := s.views[0].textLayout, s.views[1].textLayout
		if got.bodyWidth != want.bodyWidth || !slices.Equal(got.lines, want.lines) || !slices.Equal(got.numbers, want.numbers) {
			t.Fatalf("edit %d: layout differs for %q", i, text)
		}
	}
}

func TestLongLineMetricsAndHitTest(t *testing.T) {
	text := "header\n" + strings.Repeat("AVé W界", 1700)
	o := TextAreaOptions{NoWrap: true, LineNumbers: true}
	s, draw := widgetFrames(t, func(u *UI) { u.TextArea("body", "", &text, 125, o) })
	s.focus = "body"
	for _, replacement := range []string{"", "é", "AV", "山"} {
		text = text[:len(text)-3] + replacement + "界"
		draw()
		a := s.views[0].textLayout
		line := a.lines[1]
		face := a.key.font
		for _, distance := range []int{0, 47, 520, 1200, 5300} {
			at := line.end - distance
			for at < len(text) && !utf8.RuneStart(text[at]) {
				at--
			}
			x := face.width(text[line.start:at], 1)
			if got := a.advance(line.start, at); got != x {
				t.Fatalf("advance at %d: %v vs %v", at, got, x)
			}
			start, offset := a.visibleStart(line, x)
			if got := start + face.indexAt(text[start:], offset, 1); got != line.start+face.indexAt(text[line.start:], x, 1) {
				t.Fatalf("hit near %d: got %d", at, got)
			}
		}
	}
}
