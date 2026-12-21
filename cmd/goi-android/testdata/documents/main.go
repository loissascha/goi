// Android picker regression fixture. Each action runs on a worker.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/desktop"
)

func check(action string) error {
	ctx := context.Background()
	o := desktop.FileDialog{Filters: []desktop.FileFilter{{Name: "Project", Extensions: []string{"goitest"}}}}
	const name = "Grüße.goitest"
	data := bytes.Repeat([]byte{0, 255, 1, 128}, 2<<20)
	switch action {
	case "Save":
		return desktop.SaveDocument(ctx, o, name, data)
	case "Share":
		return desktop.ShareDocument(ctx, name, data)
	case "Timeout":
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if _, err := desktop.OpenDocuments(ctx, o); !errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("expected timeout, got %v", err)
		}
		return nil
	}
	o.Multiple = true
	docs, err := desktop.OpenDocuments(ctx, o)
	if err != nil {
		return err
	}
	if len(docs) != 2 {
		return fmt.Errorf("select two files, got %d", len(docs))
	}
	found := false
	for _, d := range docs {
		info, err := d.Stat()
		if err != nil {
			return err
		}
		if d.Name != name {
			continue
		}
		found = true
		if info.Size() != -1 && info.Size() != int64(len(data)) {
			return fmt.Errorf("size %d", info.Size())
		}
		if _, err := d.ReadAll(ctx, int64(len(data)-1)); err == nil {
			return errors.New("limit ignored")
		}
		got, err := d.ReadAll(ctx, int64(len(data)))
		if err != nil {
			return err
		}
		if !bytes.Equal(got, data) {
			return errors.New("data mismatch")
		}
	}
	if !found {
		return fmt.Errorf("select %s", name)
	}
	return nil
}

func main() {
	done := make(chan string, 1)
	status := "Save once, then select that file and another."
	busy := false
	err := goi.Run(goi.Options{Title: "Document checks", OnDemand: true}, func(u *goi.UI) {
		select {
		case status = <-done:
			busy = false
		default:
		}
		if busy {
			u.Label("Waiting…")
			return
		}
		for _, action := range []string{"Save", "Open two", "Timeout", "Share"} {
			if u.Button(action, action) {
				wake := u.Waker()
				busy = true
				go func() {
					if err := check(action); err != nil {
						done <- err.Error()
					} else {
						done <- action + " passed"
					}
					wake.RequestRedraw()
				}()
				u.RequestRedraw()
			}
		}
		u.Label(status)
	})
	if err != nil {
		log.Print(err)
	}
}
