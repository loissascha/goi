// Command starterchecklist tracks a short, repeatable preflight checklist.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/loissascha/goi"
)

//go:embed tasks.txt
var tasks string

func main() {
	smoke := flag.Bool("smoke", false, "close after the first frame")
	flag.Parse()
	items := strings.Split(strings.TrimSpace(tasks), "\n")
	done := make([]bool, len(items))
	opts := goi.Options{
		Title: "Checklist", AppID: "io.example.Checklist",
		Width: 420, Height: 340, OnDemand: true,
	}
	err := goi.Run(opts, func(u *goi.UI) {
		if u.Button("reset", "Start over") {
			clear(done)
		}
		count := 0
		for i, item := range items {
			u.Checkbox("task/"+strconv.Itoa(i), strings.TrimSpace(item), &done[i])
			if done[i] {
				count++
			}
		}
		u.Progress(float32(count) / float32(len(items)))
		u.Label(fmt.Sprintf("%d of %d complete", count, len(items)))
		if *smoke {
			u.Close()
		}
	})
	if err != nil {
		log.Fatal(err)
	}
}
