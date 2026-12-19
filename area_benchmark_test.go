//go:build !sdl3

package goi

import (
	"strings"
	"testing"
)

func BenchmarkAreaWorkload(b *testing.B) {
	for _, name := range []string{"WrappedEdit", "LongLineEnd", "LongLineEdit"} {
		b.Run(name, func(b *testing.B) {
			var ed TextEditor
			o := TextAreaOptions{Editor: &ed, LineNumbers: true, NoWrap: name != "WrappedEdit"}
			text := strings.Repeat("AVé ", 25000)
			at := len(text)
			if !o.NoWrap {
				text = strings.Repeat(strings.Repeat("Mountain light ", 8)+"\n", 10000)
				at = len(text) / 2
			}
			ed.Select(at, at)
			cache, err := newTextCache(nil)
			if err != nil {
				b.Fatal(err)
			}
			defer cache.close()
			s := windowState{cache: cache, theme: Dark(), frame: func(u *UI) { u.TextArea("body", "", &text, 400, o) }}
			s.focus = "body"
			r := &Renderer{}
			r.commands.ResetAtlas()
			frame := func() {
				r.commands.Begin(640, 480, 1)
				if _, _, err := s.draw(r, 640, 480, 1); err != nil {
					b.Fatal(err)
				}
			}
			for range 3 {
				frame()
			}
			b.ReportAllocs()
			for b.Loop() {
				if name != "LongLineEnd" {
					if ed.Cursor == at {
						s.send("body", action{text: "x"})
					} else {
						s.send("body", action{key: keyBackspace})
					}
				}
				frame()
			}
		})
	}
}
