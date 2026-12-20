// Command netcheck exercises Android DNS, TLS and an HTTPS response on demand.
package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/loissascha/goi"
)

func check(ctx context.Context) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.com/", nil)
	if err != nil {
		return err.Error()
	}
	client := http.Client{Timeout: 12 * time.Second}
	defer client.CloseIdleConnections()
	res, err := client.Do(req)
	if err != nil {
		return err.Error()
	}
	defer res.Body.Close()
	if res.TLS == nil || len(res.TLS.VerifiedChains) == 0 {
		return "No verified TLS connection"
	}
	return "HTTPS: " + res.Status
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan string, 1)
	busy := false
	status := "Ready"
	err := goi.Run(goi.Options{Title: "Network check", OnDemand: true}, func(u *goi.UI) {
		select {
		case status = <-result:
			busy = false
		default:
		}
		if u.Button("check", "Check https://example.com") && !busy {
			busy = true
			status = "Connecting…"
			wake := u.Waker()
			go func() {
				result <- check(ctx)
				wake.RequestRedraw()
			}()
		}
		u.TextArea("status", "", &status, 200, goi.TextAreaOptions{ReadOnly: true})
	})
	if err != nil {
		log.Fatal(err)
	}
}
