// Command webview exercises an offline HTML page and an optional website.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/webview"
)

//go:embed local.html
var page string

func main() {
	renderer := flag.String("renderer", "auto", "graphics API")
	check := flag.Bool("check", false, "verify local script and Go evaluation, then exit (desktop)")
	app := flag.Bool("app", false, "show only the page")
	file := flag.String("html", "", "load a self-contained HTML file instead of the demo page")
	flag.Parse()
	if *check && (*app || *file != "" || flag.NArg() != 0) || *file != "" && flag.NArg() != 0 || flag.NArg() > 1 {
		log.Fatal("use -check alone, or choose either -html file or a URL")
	}
	if *file != "" {
		data, err := os.ReadFile(*file)
		if err != nil {
			log.Fatal(err)
		}
		page = string(data)
	}
	b := webview.New()
	defer b.Close()
	address := "https://example.com"
	b.LoadHTML(page)
	if flag.NArg() > 0 && !*check {
		address = flag.Arg(0)
		if err := b.Navigate(address); err != nil {
			log.Print(err)
			return
		}
	}
	var message string
	start := time.Now()
	sent, passed := false, false
	err := goi.Run(goi.Options{Title: "Goi WebView", Width: 900, Height: 680, Renderer: *renderer, OnDemand: true}, func(u *goi.UI) {
		if *app {
			if err := b.State().Err; err != nil {
				u.Label(err.Error())
			}
			b.View(u, 0)
			return
		}
		u.TextField("address", "https://…", &address)
		row := u.Columns(3)
		if row[0].Button("load", "Open") {
			message = ""
			if err := b.Navigate(address); err != nil {
				message = err.Error()
			}
		}
		if row[1].Button("local", "Local HTML") {
			message = ""
			b.LoadHTML(page)
		}
		if row[2].Button("js", "Run JS") {
			b.Eval(`document.title="From Goi"; document.body.style.background="#d8f6df"`)
		}
		row = u.Columns(4)
		if row[0].Button("back", "Back") {
			b.Back()
		}
		if row[1].Button("next", "Forward") {
			b.Forward()
		}
		if row[2].Button("reload", "Reload") {
			b.Reload()
		}
		if row[3].Button("stop", "Stop") {
			b.Stop()
		}
		s := b.State()
		switch {
		case message != "":
			u.Label(message)
		case s.Err != nil:
			u.Label(s.Err.Error())
		case s.Loading:
			u.Label("Loading…")
		default:
			u.Label(s.Title + "  " + s.URL)
		}
		b.View(u, 0)
		if *check {
			if !sent && !s.Loading && s.Title == "Local ready" {
				sent = true
				b.Eval(`document.title="From Goi"`)
			}
			passed = sent && s.Title == "From Goi"
			if passed || s.Err != nil || time.Since(start) > 15*time.Second {
				fmt.Printf("%s: %+v\n", goi.Backend, s)
				u.Close()
			}
			u.RequestRedrawAfter(100 * time.Millisecond)
		}
	})
	if err != nil {
		log.Fatal(err)
	}
	if *check && !passed {
		log.Fatal("local WebView check failed")
	}
}
