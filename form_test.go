//go:build !sdl3

package goi

import "testing"

func TestForm(t *testing.T) {
	var name, notes string
	var disabled, hidden, fieldSubmit bool
	var submits, saves int
	s, draw := widgetFrames(t, func(u *UI) {
		if u.Form("files", func(f *UI) {
			row := f.Split(Flex(1), Fixed(70), Fixed(90))
			if !hidden {
				row[1].Disabled(disabled, func(b *UI) { b.SubmitButton("load", "Load") })
			}
			fieldSubmit = row[0].TextField("name", "Name", &name)
			if row[2].Button("save", "Save", f.PrimaryButton()) {
				saves++
			}
			f.TextArea("notes", "", &notes, 80)
		}) {
			submits++
		}
	})
	in := s.backendInput()
	s.focus = "name"
	in.Text("Harbor")
	in.Key(keyEnter, false)
	in.Key(keyEnter, false)
	draw()
	if !fieldSubmit || submits != 1 || name != "Harbor" || saves != 0 {
		t.Fatal(fieldSubmit, submits, name, saves)
	}
	draw()
	in.Key(keyEnter, false)
	disabled = true
	draw()
	disabled, hidden = false, true
	in.Key(keyEnter, false)
	draw()
	hidden = false
	s.focus = "notes"
	in.Key(keyEnter, false)
	draw()
	s.focus = "save"
	in.Key(keyEnter, false)
	draw()
	if submits != 1 || notes != "\n" || saves != 1 {
		t.Fatal(submits, notes, saves)
	}
	s.send("load", action{click: true})
	draw()
	if submits != 2 {
		t.Fatal(submits)
	}
}

func TestFormNext(t *testing.T) {
	var user, pass, query, other string
	var login, search int
	s, draw := widgetFrames(t, func(u *UI) {
		if u.Form("login", func(f *UI) {
			f.TextField("user", "", &user)
			f.Button("other", "Other")
			f.Disabled(true, func(d *UI) { d.TextField("skip", "", &other) })
			f.TextField("readonly", "", &other, TextFieldOptions{ReadOnly: true})
			if f.Form("search", func(n *UI) {
				n.TextField("query", "", &query)
				n.SubmitButton("find", "Find")
			}) {
				search++
			}
			f.TextField("pass", "", &pass, TextFieldOptions{Password: true})
			f.SubmitButton("go", "Go")
		}) {
			login++
		}
	})
	in := s.backendInput()
	s.focus = "user"
	if form, next := in.FormFields(); !form || !next {
		t.Fatal("expected Next")
	}
	in.Tab(false, 300)
	if s.focus != "other" {
		t.Fatal("Tab order changed")
	}
	in.Tab(true, 300)
	in.Text("Ada")
	in.NextField(300)
	if form, next := in.FormFields(); !form || next || s.focus != "pass" {
		t.Fatal("expected Done on password", s.focus)
	}
	in.Text("secret")
	draw()
	if login != 0 || search != 0 || user != "Ada" || pass != "secret" {
		t.Fatal("Next submitted or misplaced queued text")
	}
	in.Key(keyEnter, false)
	in.DPad(keyNone, 300) // TV confirmation leaves editing before the draw.
	draw()
	s.focus = "query"
	in.DPad(keyEnter, 300)
	in.NextField(300)
	in.Key(keyEnter, false)
	draw()
	if login != 1 || search != 1 || s.focus != "query" {
		t.Fatal(login, search, s.focus)
	}
}

func BenchmarkForm(b *testing.B) {
	for _, mode := range []string{"manual", "form"} {
		b.Run(mode, func(b *testing.B) {
			user, pass := "Ada", "secret"
			fields := func(u *UI) bool {
				first := u.TextField("user", "Username", &user)
				last := u.TextField("pass", "Password", &pass, TextFieldOptions{Password: true})
				return first || last
			}
			s, draw := widgetFrames(b, func(u *UI) {
				if mode == "manual" {
					enter := fields(u)
					_ = u.Button("go", "Sign in") || enter
				} else {
					u.Form("login", func(f *UI) {
						fields(f)
						f.SubmitButton("go", "Sign in")
					})
				}
			})
			s.focus = "user"
			draw()
			b.ReportAllocs()
			for b.Loop() {
				draw()
			}
		})
	}
}
