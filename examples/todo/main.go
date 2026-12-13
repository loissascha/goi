package main

import (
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
	items := []task{{"0", "Try the checkbox", false}, {"1", "Resize the window", false}}
	next := 2
	draft := ""
	err := goi.Run(goi.Options{Title: "Tasks", Width: 540, Height: 500}, func(u *goi.UI) {
		u.Label("My tasks")
		add := false
		if u.Width < 420 {
			add = u.TextField("draft", "What needs doing?", &draft)
			if u.Button("add", "Add task") {
				add = true
			}
		} else {
			u.Row(func() { add = u.TextField("draft", "What needs doing?", &draft) }, func() {
				if u.Button("add", "Add task") {
					add = true
				}
			})
		}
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
