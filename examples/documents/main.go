// Command documents opens, saves and shares a small UTF-8 draft.
package main

import (
	"context"
	"errors"
	"log"
	"runtime"
	"unicode/utf8"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/desktop"
)

type result struct {
	status string
	text   *string
	err    error
}

func transfer(ctx context.Context, action, draft string) result {
	const name = "Goi draft.txt"
	opts := desktop.FileDialog{Filters: []desktop.FileFilter{{Name: "Text", Extensions: []string{"txt"}}}}
	switch action {
	case "Open":
		files, err := desktop.OpenDocuments(ctx, opts)
		if err != nil {
			return result{err: err}
		}
		data, err := files[0].ReadAll(ctx, 1<<20)
		if err != nil {
			return result{err: err}
		}
		if !utf8.Valid(data) {
			return result{err: errors.New("expected UTF-8 text")}
		}
		text := string(data)
		return result{status: "Opened " + files[0].Name, text: &text}
	case "Share":
		return result{status: "Share sheet opened", err: desktop.ShareDocument(ctx, name, []byte(draft))}
	default:
		return result{status: "Save requested", err: desktop.SaveDocument(ctx, opts, name, []byte(draft))}
	}
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan result, 1)
	draft, status := "Hello from Goi!\nGrüße aus Österreich.", "Open replaces this draft."
	busy := false
	err := goi.Run(goi.Options{Title: "Documents", Width: 420, Height: 380, OnDemand: true}, func(u *goi.UI) {
		select {
		case r := <-done:
			busy = false
			switch {
			case errors.Is(r.err, desktop.ErrCanceled):
				status = "Canceled"
			case r.err != nil:
				status = r.err.Error()
			default:
				status = r.status
				if r.text != nil {
					draft = *r.text
				}
			}
		default:
		}
		if busy {
			u.Label("Waiting for document…")
			return
		}
		actions := []string{"Open", "Save as"}
		if runtime.GOOS == "android" || runtime.GOOS == "ios" {
			actions = append(actions, "Share")
		}
		row := u.Columns(len(actions))
		for i, action := range actions {
			if row[i].Button(action, action) {
				busy = true
				wake, text := u.Waker(), draft
				go func() {
					done <- transfer(ctx, action, text)
					wake.RequestRedraw()
				}()
				u.RequestRedraw()
			}
		}
		u.Label(status)
		u.TextArea("draft", "Type here", &draft, 200)
	})
	if err != nil {
		log.Print(err)
	}
}
