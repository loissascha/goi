//go:build !sdl3

package goi

import "testing"

func TestDecimalLifecycle(t *testing.T) {
	v := float32(1.2345)
	var state WidgetState
	s, draw := widgetFrames(t, func(u *UI) {
		u.FloatField("f", &v, -5, 5, FloatFieldOptions{Step: .25, Precision: 2, Suffix: "s"})
		state = u.State("f")
	})
	if v != 1.2345 {
		t.Fatal("display rounding changed value")
	}
	s.focus = "f"
	in := s.backendInput()
	in.Key(keySelectAll, false)
	in.Text("-")
	draw()
	if !state.EditStarted || state.EditCommitted || v != 1.2345 {
		t.Fatal(v, state)
	}
	in.Text("0.")
	draw()
	if s.numbers["f"].text != "-0." {
		t.Fatal(s.numbers)
	}
	in.Text("75")
	draw()
	if v != -.75 || state.EditStarted {
		t.Fatal(v, state)
	}
	in.Escape()
	draw()
	if v != 1.2345 || !state.EditCanceled || state.EditCommitted {
		t.Fatal(v, state)
	}
	s.focus = "f"
	in.Key(keySelectAll, false)
	in.Text("15.25")
	in.Key(keyEnter, false)
	draw()
	if v != 5 || !state.EditStarted || !state.EditCommitted {
		t.Fatal(v, state)
	}
	in.Key(keyDown, false)
	draw()
	if v != 4.75 || !state.EditCommitted {
		t.Fatal(v, state)
	}
	in.Key(keySelectAll, false)
	in.Text("NaN")
	draw()
	s.focus = ""
	draw()
	if v != 4.75 || !state.EditCanceled {
		t.Fatal(v, state)
	}
	s.focus = "f"
	in.Key(keySelectAll, false)
	in.Text("2.25")
	draw()
	s.focus = ""
	draw()
	if v != 2.25 || !state.EditCommitted {
		t.Fatal(v, state)
	}
}

func TestSliderGesture(t *testing.T) {
	v := float32(.5)
	var state WidgetState
	s, draw := widgetFrames(t, func(u *UI) {
		u.Slider("v", &v, 0, 1)
		state = u.State("v")
	})
	s.button(35, 30, true)
	draw()
	if !state.EditStarted || state.EditCommitted {
		t.Fatal(state)
	}
	s.motion(270, 30)
	draw()
	if state.EditStarted || state.EditCommitted {
		t.Fatal(state)
	}
	s.escape()
	draw()
	if !state.EditCanceled || v != .5 {
		t.Fatal(state, v)
	}
	s.button(35, 30, true)
	s.button(500, 30, false)
	draw()
	if !state.EditStarted || !state.EditCommitted || v != 1 {
		t.Fatal(state, v)
	}
	draw()
	if state.EditStarted || state.EditCommitted || state.EditCanceled {
		t.Fatal("replayed gesture")
	}
}

func TestEditorHistory(t *testing.T) {
	for _, kind := range []string{"field", "area", "custom", "password"} {
		t.Run(kind, func(t *testing.T) {
			v := "old"
			var ed TextEditor
			s, draw := widgetFrames(t, func(u *UI) {
				switch kind {
				case "custom":
					u.Widget("v", 60, nil)
					u.EditText("v", &v, &ed)
				case "area":
					u.TextArea("v", "", &v, 60)
				default:
					u.TextField("v", "", &v, TextFieldOptions{Password: kind == "password"})
				}
				if u.Shortcut(ModShortcut, 'Z') {
					t.Fatal("document undo stole edit")
				}
			})
			s.focus = "v"
			in := s.backendInput()
			in.Key(keySelectAll, false)
			in.Text("é")
			draw()
			in.Text("λ")
			draw()
			in.Command('z', ModShortcut, false)
			draw()
			if kind == "password" {
				if v != "éλ" || len(s.histories) > 0 {
					t.Fatal("password history")
				}
				return
			}
			if v != "old" || s.selection.anchor != 0 || s.selection.cursor != 3 {
				t.Fatal(v, s.selection)
			}
			in.Command('z', ModShortcut|ModShift, false)
			draw()
			if v != "éλ" {
				t.Fatal(v)
			}
			in.PasteTo("v", "!")
			in.Command('z', ModShortcut, false)
			draw()
			if v != "éλ" {
				t.Fatal(v)
			}
			v = "external"
			in.Command('z', ModShortcut, false)
			draw()
			if v != "external" {
				t.Fatal(v)
			}
		})
	}
}

func TestPlaybackCommands(t *testing.T) {
	var button, play, stop int
	var v float32
	var text string
	s, draw := widgetFrames(t, func(u *UI) {
		if u.Shortcut(0, KeySpace) {
			play++
		}
		if u.Shortcut(0, KeyEscape) {
			stop++
		}
		if u.Button("play", "Play") {
			button++
		}
		u.Slider("level", &v, 0, 1)
		u.TextField("search", "", &text)
	})
	in := s.backendInput()
	space := func() {
		in.Track(1, ' ', keySpace, true, false)
		in.Key(keySpace, false)
		in.Track(1, ' ', keySpace, true, true)
		in.Key(keySpace, false)
		in.Track(1, 0, 0, false, false)
		draw()
	}
	s.focus = "play"
	space()
	s.focus = "level"
	space()
	s.focus = "search"
	in.Text(" ")
	space()
	esc := func() {
		in.Track(2, KeyEscape, 0, true, false)
		in.Escape()
		in.Track(2, 0, 0, false, false)
		draw()
	}
	esc()
	if stop != 0 {
		t.Fatal("editor Escape leaked")
	}
	esc()
	if play != 1 || button != 1 || text != " " || stop != 1 {
		t.Fatal(play, button, text, stop)
	}
}
