// Command workers scans source off the UI thread and delivers the result to
// an on-demand window. Build with go run ./cmd/goi-web -serve ./examples/workers.
package main

import (
	"context"
	"fmt"
	"go/scanner"
	"go/token"
	"log"
	"strings"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/worker"
)

var scan = worker.RegisterFunc("example.scan", func(ctx context.Context, src []byte) (int, error) {
	var s scanner.Scanner
	s.Init(token.NewFileSet().AddFile("example.go", -1, len(src)), src, nil, scanner.ScanComments)
	for count := 0; ; count++ {
		if count%1024 == 0 && ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if _, tok, _ := s.Scan(); tok == token.EOF {
			return count, nil
		}
	}
})

func main() {
	src := []byte(strings.Repeat("if err != nil { return err } // some code\n", 49152))
	results := make(chan string, 1)
	var cancel context.CancelFunc
	status := "Ready"
	err := goi.Run(goi.Options{Title: "Background scan", OnDemand: true}, func(u *goi.UI) {
		select {
		case status = <-results:
			cancel = nil
		default:
		}
		u.Label(status)
		if cancel != nil {
			if u.Button("cancel", "Cancel") {
				cancel()
			}
		} else if u.Button("scan", "Scan source") {
			ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
			cancel = stop
			status = "Scanning…"
			wake := u.Waker()
			wake.RequestRedraw()
			go func() {
				defer stop()
				n, err := scan.RunPriority(ctx, src, worker.High)
				if err != nil {
					results <- err.Error()
				} else {
					results <- fmt.Sprintf("%d tokens", n)
				}
				wake.RequestRedraw()
			}()
		}
	})
	if cancel != nil {
		cancel()
	}
	if err != nil {
		log.Fatal(err)
	}
}
