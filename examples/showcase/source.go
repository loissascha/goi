package main

import (
	"embed"
	"path/filepath"
	"strings"

	"github.com/loissascha/goi"
)

//go:embed main.go canvas.go data.go workspace.go pickers.go desktop.go
var sources embed.FS

var pageFiles = [pageCount]string{"main.go", "data.go", "workspace.go", "pickers.go", "desktop.go"}

const wideNavigation = 740

type sourceView struct {
	open   bool
	file   string
	text   string
	editor goi.TextEditor
}

func (s *sourceView) load(file string) {
	data, err := sources.ReadFile(file)
	if err != nil {
		s.text = err.Error()
		return
	}
	s.file, s.text = file, strings.ReplaceAll(string(data), "\t", "    ")
	s.editor = goi.TextEditor{}
	entry := ") frame(ui *goi.UI)"
	if file == "main.go" {
		entry = ") widgets(ui *goi.UI)"
	} else if file == "canvas.go" {
		entry = ") preview(ui *goi.UI)"
	}
	if pos := strings.Index(s.text, entry); pos >= 0 {
		// TextArea reveals the caret at the bottom when jumping forward.
		// Include the first few lines of the function in the initial view.
		for range 8 {
			n := strings.IndexByte(s.text[pos:], '\n')
			if n < 0 {
				break
			}
			pos += n + 1
		}
		s.editor.Select(pos, pos)
	}
}

// Restrict navigation to the gallery files embedded in this executable.
func (s *sourceView) inspect(page int, i goi.Inspector) {
	file := filepath.Base(i.File)
	if i.Line <= 0 || file != pageFiles[page] && !(page == widgetsPage && file == "canvas.go") {
		return
	}
	if file != s.file {
		s.load(file)
	}
	pos := 0
	for line := 1; line < i.Line; line++ {
		n := strings.IndexByte(s.text[pos:], '\n')
		if n < 0 {
			return
		}
		pos += n + 1
	}
	text, _, _ := strings.Cut(s.text[pos:], "\n")
	s.editor.Select(pos, pos+len(text))
}

func (g *gallery) navigation(ui *goi.UI) {
	tabs, tools := ui, ui
	if ui.AvailableWidth() >= wideNavigation {
		row := ui.Split(goi.Flex(1), goi.Fixed(230))
		tabs, tools = row[0], row[1]
	}
	tabs.Tabs("pages", pages, &g.page)
	tabs.Tooltip("pages", "Use Left and Right to switch pages")
	buttons := tools.Columns(2)
	open := buttons[0].Button("source", "Source") || ui.Shortcut(goi.ModShortcut, 'U')
	buttons[0].Tooltip("source", "View examples/showcase/"+pageFiles[g.page]+" (Ctrl/Cmd+U)")
	label := "Inspect"
	if g.inspect {
		label = "Pointer"
		if g.inspector.FollowFocus {
			label = "Focus"
		}
	}
	if buttons[1].Button("inspect", label) || ui.Shortcut(goi.ModShortcut, 'I') {
		switch {
		case !g.inspect:
			g.inspect = true
		case !g.inspector.FollowFocus:
			g.inspector.FollowFocus = true
		default:
			g.inspect, g.inspector.FollowFocus = false, false
		}
	}
	buttons[1].Tooltip("inspect", "Ctrl/Cmd+I: inspect pointer, focus, then off")
	if open {
		g.source.open = true
		g.source.load(pageFiles[g.page])
		if g.inspect {
			g.source.inspect(g.page, g.inspector)
		}
	}
	if g.source.open {
		g.source.show(ui, open)
	} else if g.inspect {
		ui.Inspect(&g.inspector)
	}
}

func (s *sourceView) show(ui *goi.UI, opening bool) {
	ui.Modal("source-view", &s.open, goi.ModalOptions{Width: 940, Height: 660, DismissOutside: true}, func(m *goi.UI) {
		row := m.Split(goi.Flex(1), goi.Fixed(86))
		if s.file == "main.go" || s.file == "canvas.go" {
			next := "canvas.go"
			if s.file == next {
				next = "main.go"
			}
			if row[0].Button("switch-file", s.file+"  →  "+next) {
				s.load(next)
				opening = true
			}
		} else {
			heading(row[0], "examples/showcase/"+s.file)
		}
		if row[1].Button("close-source", "Close") {
			m.CloseModal()
		}
		id := "source-text/" + s.file
		if opening {
			m.Focus(id)
		}
		m.TextArea(id, "", &s.text, max(100, m.AvailableHeight()), goi.TextAreaOptions{
			Editor: &s.editor, ReadOnly: true, LineNumbers: true,
		})
	})
}
