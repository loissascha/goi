// A single route table for touch, keyboard, mouse, remote and browser.
package main

import (
	"log"
	"os"

	"github.com/loissascha/goi"
)

func main() {
	nav := goi.NewRouter("/dashboard")
	nav.LinkOrigin = "goiroutes://app"
	if len(os.Args) == 2 {
		nav.OpenURL(os.Args[1])
	}
	var locked bool
	nav.Allow = func(from, to string) bool { return !locked }
	err := goi.Run(goi.Options{Title: "Routes", Router: nav, OnDemand: true}, func(u *goi.UI) {
		u.Window().SetTitle("Routes: " + nav.Location())
		u.Label(nav.Location())
		u.RouteLink("dashboard", "Dashboard", "/dashboard")
		u.RouteLink("profile", "Profile", "/profile")
		u.RouteLink("movie", "Movie details", "/movies/42?tab=cast")
		if u.Button("back", "Back") {
			nav.Back()
		}
		if u.Button("forward", "Forward") {
			nav.Forward()
		}
		u.Checkbox("lock", "Block navigation", &locked)
		switch nav.Path() {
		case "/dashboard":
			u.Label("Dashboard")
		case "/profile":
			u.Label("Your profile")
		default:
			if p, ok := nav.Match("/movies/:id"); ok {
				u.Label("Movie " + p["id"] + " · " + nav.Query("tab"))
				if u.Button("overview", "Show overview") {
					nav.Replace(nav.Path() + "?tab=overview")
				}
			} else {
				u.Label("Page not found")
			}
		}
	})
	if err != nil {
		log.Fatal(err)
	}
}
