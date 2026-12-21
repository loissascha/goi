// Command video plays an embedded A/V sync test or a path/URL from video-source.txt.
package main

import (
	"bytes"
	_ "embed"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/video"
)

//go:embed check.mp4
var clip []byte

func open() (*video.Player, error) {
	data, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), "video-source.txt"))
	if os.IsNotExist(err) {
		return video.OpenReader(bytes.NewReader(clip))
	}
	if err != nil {
		return nil, err
	}
	return video.Open(strings.TrimSpace(string(data)))
}

func main() {
	p, err := open()
	if err != nil {
		log.Print(err)
		return
	}
	defer p.Close()
	err = goi.Run(goi.Options{Title: "Video", OnDemand: true}, func(u *goi.UI) {
		video.View(u, p, max(48, u.AvailableHeight()-3*(u.Theme.Height+u.Theme.Gap)))
		video.Controls(u, "transport", p)
	})
	if err != nil {
		log.Print(err)
	}
}
