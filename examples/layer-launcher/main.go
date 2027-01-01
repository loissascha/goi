package main

import (
	"fmt"
	"strings"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/examples/internal/layerdemo"
	"github.com/loissascha/goi/layer"
)

func main() {
	o := layerdemo.Options("goi-launcher", 14, 38)
	o.Layer, o.Keyboard = layer.Overlay, layer.KeyboardExclusive
	o.Width, o.Height = 440, 372
	apps := []string{"Calculator", "Calendar", "Editor", "Files", "Settings", "Terminal"}
	query := ""
	first := true
	selected, move := 0, 0
	enter, escape := false, false
	o.OnKey = func(k layer.Key) bool {
		switch k {
		case layer.Down:
			move++
		case layer.Up:
			move--
		case layer.Escape:
			escape = true
		case layer.Enter:
			enter = true
		default:
			return false
		}
		return true
	}
	layerdemo.Check(layer.Run(o, func(u *goi.UI) {
		if first {
			u.Focus("search")
			first = false
		}
		before := query
		u.TextField("search", "Search applications", &query)
		if before != query {
			selected = 0
		}
		var matches []string
		for _, name := range apps {
			if strings.Contains(strings.ToLower(name), strings.ToLower(query)) {
				matches = append(matches, name)
			}
		}
		if len(matches) == 0 {
			u.Label("No matches")
		} else {
			selected = ((selected+move)%len(matches) + len(matches)) % len(matches)
		}
		for i, name := range matches {
			style := u.GhostButton()
			if i == selected {
				style = u.PrimaryButton()
			}
			if u.Button(name, name, style) || enter && i == selected {
				fmt.Println("Selected:", name)
				u.Close()
			}
		}
		if u.Button("cancel", "Close") || escape {
			u.Close()
		}
		move, enter = 0, false
	}))
}
