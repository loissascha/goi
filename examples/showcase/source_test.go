package main

import (
	"strings"
	"testing"
)

func TestPageSources(t *testing.T) {
	var s sourceView
	for _, file := range append(pageFiles[:], "canvas.go") {
		s.load(file)
		start := strings.LastIndex(s.text[:s.editor.Cursor], "func (")
		if s.file != file || start < 0 || strings.Count(s.text[start:s.editor.Cursor], "\n") != 8 || strings.Contains(s.text, "\t") {
			t.Errorf("%s: missing page entry at byte %d", file, s.editor.Cursor)
		}
	}
}
