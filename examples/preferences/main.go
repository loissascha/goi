// Command preferences demonstrates application-owned translations and key bindings.
package main

import (
	"fmt"
	"log"

	"github.com/loissascha/goi"
)

type messages struct {
	title, mirror, help, larger, smaller, apply, reset, invalid, conflict, sample string
}

var languages = []messages{
	{
		title: "Reading preferences", mirror: "Mirror the layout",
		help:   "Enter a shortcut such as Primary+K. Clear a field to remove its shortcut. Changes last until you close the window.",
		larger: "Larger text", smaller: "Smaller text", apply: "Apply", reset: "Restore defaults",
		invalid: "Check the shortcut for %s.", conflict: "Choose different shortcuts for the two commands.",
		sample: "On the path around the lake, the last of the morning mist lifted and the mountains came into view.",
	},
	{
		title: "Leseeinstellungen", mirror: "Anordnung spiegeln",
		help:   "Geben Sie eine Tastenkombination wie Primary+K ein. Lassen Sie das Feld leer, um die Zuordnung zu entfernen. Die Änderungen gelten bis zum Schließen des Fensters.",
		larger: "Schrift vergrößern", smaller: "Schrift verkleinern", apply: "Übernehmen", reset: "Standardwerte wiederherstellen",
		invalid: "Tastenkombination für „%s“ prüfen.", conflict: "Verwenden Sie für die beiden Befehle unterschiedliche Tastenkombinationen.",
		sample: "Auf dem Weg um den See lichtete sich der letzte Morgennebel und gab den Blick auf die Berge frei.",
	},
}

var defaults = [2]string{"Primary+J", "Primary+K"}
var commands = []goi.Tool{{ID: "larger"}, {ID: "smaller"}}

func bind(keys [2]string) ([]goi.Tool, error) {
	return goi.BindShortcuts(commands, map[string]string{"larger": keys[0], "smaller": keys[1]})
}

func main() {
	language := 0
	mirror := false
	size := 18
	draft := defaults
	active, err := bind(defaults)
	if err != nil {
		log.Fatal(err)
	}
	var rejected bool
	err = goi.Run(goi.Options{Title: languages[0].title, Width: 680, Height: 660, MinWidth: 340, MinHeight: 350, OnDemand: true}, func(u *goi.UI) {
		if mirror {
			u.Direction = goi.RightToLeft
		}
		m := languages[language]
		u.Window().SetTitle(m.title)
		u.Label(m.title, u.HeadingStyle())
		if u.Tabs("language", []string{"English", "Deutsch"}, &language) {
			u.RequestRedraw()
		}
		if u.Checkbox("mirror", m.mirror, &mirror) {
			u.RequestRedraw()
		}
		u.Label(m.help, goi.LabelStyle{Wrap: true})
		labels := [2]string{m.larger, m.smaller}
		width := max(u.MeasureText(m.larger).W, u.MeasureText(m.smaller).W) + 12
		resetClicked := false
		submit := u.Form("shortcuts", func(u *goi.UI) {
			for i, tool := range commands {
				label, field := u, u
				if u.AvailableWidth() >= width+220 {
					row := u.Split(goi.Fixed(width), goi.Flex(1))
					label, field = row[0], row[1]
				}
				label.Label(labels[i])
				id := "key/" + tool.ID
				field.TextField(id, "", &draft[i])
				if field.State(id).Changed {
					rejected = false
				}
			}
			apply, reset := u, u
			if u.AvailableWidth() >= 2*u.MeasureText(m.reset).W+72 {
				row := u.Columns(2)
				apply, reset = row[0], row[1]
			}
			apply.SubmitButton("apply", m.apply, u.PrimaryButton())
			resetClicked = reset.Button("reset", m.reset)
		})
		if resetClicked {
			draft = defaults
			u.RequestRedraw()
		}
		if submit || resetClicked {
			next, err := bind(draft)
			rejected = err != nil
			if !rejected {
				active = next
			}
		}
		if rejected {
			msg := m.conflict
			for i, text := range draft {
				if _, err := goi.ParseShortcut(text); err != nil {
					msg = fmt.Sprintf(m.invalid, labels[i])
					break
				}
			}
			s := u.ErrorStyle()
			s.Wrap = true
			u.Label(msg, s)
		}
		u.Separator()
		for i := range active {
			active[i].Label = labels[i]
			if key := active[i].Shortcut.String(); key != "" {
				active[i].Label += "  (" + key + ")"
			}
		}
		switch u.Toolbar(active) {
		case "larger":
			size = min(36, size+2)
		case "smaller":
			size = max(12, size-2)
		}
		u.Label(fmt.Sprintf("%d px", size), u.CaptionStyle())
		u.Label(m.sample, goi.LabelStyle{FontSize: float32(size), Wrap: true})
	})
	if err != nil {
		log.Fatal(err)
	}
}
