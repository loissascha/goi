package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/loissascha/goi/desktop"
)

type result struct {
	message string
	text    *string
	err     error
}

func (a *lab) transfer(action, text string) {
	if a.task != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	ch := make(chan result, 1)
	a.task, a.cancel, a.msg = ch, cancel, action
	go func() { defer cancel(); ch <- perform(ctx, action, text) }()
}

func (a *lab) receive() {
	select {
	case r := <-a.task:
		a.task = nil
		a.cancel = nil
		switch {
		case errors.Is(r.err, desktop.ErrCanceled) || errors.Is(r.err, context.Canceled):
			a.msg = "Canceled"
		case r.err != nil:
			a.msg = r.err.Error()
		default:
			a.msg = r.message
			if r.text != nil {
				a.sample = *r.text
			}
		}
	default:
	}
}

func perform(ctx context.Context, action, text string) result {
	opts := desktop.FileDialog{Filters: []desktop.FileFilter{{Name: "Text", Extensions: []string{"txt"}}}}
	const file = "Goi sample.txt"
	switch action {
	case "Open":
		files, err := desktop.OpenDocuments(ctx, opts)
		if err != nil {
			return result{err: err}
		}
		if len(files) == 0 {
			return result{err: desktop.ErrCanceled}
		}
		data, err := files[0].ReadAll(ctx, 64<<10)
		if err != nil {
			return result{err: err}
		}
		if !utf8.Valid(data) {
			return result{err: errors.New("Expected a UTF-8 text file")}
		}
		value := string(data)
		return result{message: fmt.Sprintf("Opened %s · %d bytes", files[0].Name, len(data)), text: &value}
	case "Save as":
		return result{message: "Export complete", err: desktop.SaveDocument(ctx, opts, file, []byte(text))}
	case "Share", "Report":
		name := file
		if action == "Report" {
			name = "Goi hardware results.txt"
		}
		return result{message: "Share sheet finished", err: desktop.ShareDocument(ctx, name, []byte(text))}
	case "HTTPS":
		client := http.Client{Timeout: 12 * time.Second}
		defer client.CloseIdleConnections()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.com/", nil)
		if err != nil {
			return result{err: err}
		}
		start := time.Now()
		response, err := client.Do(req)
		if err != nil {
			return result{err: err}
		}
		defer response.Body.Close()
		if response.TLS == nil || len(response.TLS.VerifiedChains) == 0 {
			return result{err: errors.New("TLS verification missing")}
		}
		return result{message: fmt.Sprintf("HTTPS %s · verified TLS · %d ms", response.Status, time.Since(start).Milliseconds())}
	}
	return result{err: errors.New("Unknown operation")}
}
