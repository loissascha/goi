// Command largeedit times TextArea calls on two editable in-memory documents.
package main

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/loissascha/goi"
)

func main() {
	var paragraphs strings.Builder
	for i := 1; i <= 10000; i++ {
		fmt.Fprintf(&paragraphs, "Observation %05d   The last light crosses the ridge. A narrow trail runs from the lake to the pass above the old forest.\n", i)
	}
	docs := [2]string{strings.TrimSuffix(paragraphs.String(), "\n"), strings.Repeat("AVé ", 25000)}
	var editors [2]goi.TextEditor
	current := 0
	focus := true
	var lastEdit time.Duration
	var samples int
	if err := goi.Run(goi.Options{Title: "Large text • Goi", Width: 820, Height: 570, OnDemand: true}, func(u *goi.UI) {
		row := u.Columns(3)
		for i, title := range []string{"10,000 paragraphs", "100,000 characters"} {
			if row[i].Button(title, title) {
				current = i
				focus = true
				lastEdit = 0
				samples = 0
			}
		}
		if row[2].Button("jump", "Jump to end") {
			focus = true
		}
		text, ed := &docs[current], &editors[current]
		id := [2]string{"paragraphs", "line"}[current]
		if focus {
			ed.Select(len(*text), len(*text))
			u.Focus(id)
			focus = false
		}
		u.Label("Type at the caret, select text or resize the window. Changes stay in memory.")
		start := time.Now()
		if u.TextArea(id, "", text, max(90, u.AvailableHeight()-54), goi.TextAreaOptions{Editor: ed, LineNumbers: true, NoWrap: current == 1}) {
			lastEdit = time.Since(start)
			samples++
		}
		u.Label(fmt.Sprintf("%d bytes    Caret byte %d    Edit frames %d    Last TextArea edit %s", len(*text), ed.Cursor, samples, lastEdit.Round(time.Microsecond)))
	}); err != nil {
		log.Fatal(err)
	}
}
