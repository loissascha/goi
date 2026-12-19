package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"strconv"
	"strings"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/storage"
)

type task struct {
	Text string
	Done bool
	id   int
}

const appID = "io.github.loissascha.goi.todo"

func main() {
	renderer := flag.String("renderer", "", "renderer supported by the selected backend")
	flag.Parse()
	items := []task{{Text: "Try the checkbox"}, {Text: "Resize the window"}}
	draft := ""
	ctx := context.Background()
	tasks, session := storage.Persistent(appID), storage.Session(appID)
	saved, err := tasks.Get(ctx, "tasks")
	if err == nil {
		var restored []task
		if err = json.Unmarshal(saved, &restored); err == nil {
			items = restored
		}
	}
	canSave := err == nil || errors.Is(err, storage.ErrNotFound)
	for i := range items {
		items[i].id = i
	}
	next := len(items)
	message := ""
	if !canSave {
		message = "Couldn't load tasks. Changes will stay in memory."
	}
	if b, e := session.Get(ctx, "draft"); e == nil {
		draft = string(b)
	}
	// Serialize writes so an older snapshot cannot overtake the latest edit.
	save := func(snapshot []task) error {
		b, e := json.Marshal(snapshot)
		if e != nil {
			return e
		}
		return tasks.Put(ctx, "tasks", b)
	}
	var pending []task
	var writing chan error
	changed := false
	err = goi.Run(goi.Options{Title: "Tasks", Width: 540, Height: 500, Renderer: *renderer, OnDemand: true, ScreenReader: goi.Backend == "goiweb"}, func(u *goi.UI) {
		u.Label("My tasks")
		field, button := u, u
		if u.Width >= 420 {
			// Give the field all the space left after the button and gap.
			form := u.Split(goi.Flex(1), goi.Fixed(110))
			field, button = form[0], form[1]
		}
		before := draft
		submitted := field.TextField("draft", "What needs doing?", &draft)
		add := button.Button("add", "Add task") || submitted
		if label := strings.TrimSpace(draft); add && label != "" {
			items = append(items, task{Text: label, id: next})
			next++
			changed = true
			draft = ""
		}
		u.Separator()
		done := 0
		for i := range items {
			t := &items[i]
			if u.Checkbox("task/"+strconv.Itoa(t.id), t.Text, &t.Done) {
				changed = true
			}
			if t.Done {
				done++
			}
		}
		u.Progress(float32(done) / float32(max(1, len(items))))
		u.Label(strconv.Itoa(done) + " of " + strconv.Itoa(len(items)) + " complete")
		if done > 0 && u.Button("clear", "Clear completed") {
			kept := items[:0]
			for _, t := range items {
				if !t.Done {
					kept = append(kept, t)
				}
			}
			items = kept
			changed = true
			u.RequestRedraw()
		}
		if before != draft {
			var e error
			if draft == "" {
				e = session.Delete(ctx, "draft")
			} else {
				e = session.Put(ctx, "draft", []byte(draft))
			}
			if e != nil {
				u.Toast("Draft storage unavailable", 0)
			}
		}
		select {
		case e := <-writing:
			writing = nil
			message = "Tasks saved"
			if e != nil {
				message = "Save failed: " + e.Error()
			}
		default:
		}
		if changed && canSave && writing == nil {
			changed = false
			message = "Saving…"
			writing = make(chan error, 1)
			pending = append(pending[:0], items...)
			wake := u.Waker()
			go func(snapshot []task, result chan<- error) {
				result <- save(snapshot)
				wake.RequestRedraw()
			}(pending, writing)
		}
		if message != "" {
			u.Label(message)
		}
	})
	// Flush pending changes on a normal close. Closing the browser tab
	// itself can terminate Go immediately, so save during use as well.
	if writing != nil {
		if e := <-writing; e != nil {
			log.Print(e)
		}
	}
	if changed && canSave {
		if e := save(items); e != nil {
			log.Print(e)
		}
	}
	if err != nil {
		log.Fatal(err)
	}
}
