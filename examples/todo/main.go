package main

import (
	"flag"
	"log"
	"strconv"
	"strings"

	"github.com/loissascha/goi"
)

type task struct {
	id, text string
	done     bool
}

func main() {
	renderer := flag.String("renderer", "", "renderer supported by the selected backend")
	flag.Parse()
	items := []task{{"0", "Try the checkbox", false}, {"1", "Resize the window", false}}
	next := 2
	draft := ""
	err := goi.Run(goi.Options{Title: "Tasks", Width: 540, Height: 500, Renderer: *renderer}, func(u *goi.UI) {
		u.Label("My tasks")
		field, button := u, u
		if u.Width >= 420 {
			// Give the field all the space left after the button and gap.
			form := u.Split(goi.Flex(1), goi.Fixed(110))
			field, button = form[0], form[1]
		}
		submitted := field.TextField("draft", "What needs doing?", &draft)
		add := button.Button("add", "Add task") || submitted
		if label := strings.TrimSpace(draft); add && label != "" {
			items = append(items, task{id: strconv.Itoa(next), text: label})
			next++
			draft = ""
		}
		u.Separator()
		done := 0
		for i := range items {
			t := &items[i]
			u.Checkbox("task/"+t.id, t.text, &t.done)
			if t.done {
				done++
			}
		}
		u.Progress(float32(done) / float32(max(1, len(items))))
		u.Label(strconv.Itoa(done) + " of " + strconv.Itoa(len(items)) + " complete")
		if done > 0 && u.Button("clear", "Clear completed") {
			kept := items[:0]
			for _, t := range items {
				if !t.done {
					kept = append(kept, t)
				}
			}
			items = kept
		}
	})
	if err != nil {
		log.Fatal(err)
	}
}
