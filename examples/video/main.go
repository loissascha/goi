// Command video plays an embedded A/V sync test or a supplied path/URL.
package main

import (
	"bufio"
	"bytes"
	_ "embed"
	"errors"
	"flag"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/video"
)

//go:embed check.mp4
var clip []byte

func open() (*video.Player, error) {
	if flag.Arg(0) == "-" {
		scanner := bufio.NewScanner(os.Stdin)
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return nil, err
			}
			return nil, errors.New("expected a video path or URL on stdin")
		}
		return video.Open(strings.TrimSpace(scanner.Text()))
	}
	if flag.NArg() == 1 {
		return video.Open(flag.Arg(0))
	}
	if runtime.GOOS != "android" {
		return video.OpenReader(bytes.NewReader(clip))
	}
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
	renderer := flag.String("renderer", "", "graphics API")
	flag.Parse()
	p, err := open()
	if err != nil {
		log.Print(err)
		return
	}
	defer func() { p.Close() }()
	var stream, message string
	err = goi.Run(goi.Options{Title: "Video", Width: 900, Height: 640, Renderer: *renderer, OnDemand: true}, func(u *goi.UI) {
		if runtime.GOOS == "js" {
			row := u.Columns(3)
			row[0].TextField("url", "Paste HTTP(S) video URL", &stream, goi.TextFieldOptions{Password: true})
			load := row[1].Button("load", "Open stream")
			reset := row[2].Button("reset", "Test clip")
			if load || reset {
				var next *video.Player
				var err error
				if reset {
					next, err = video.OpenReader(bytes.NewReader(clip))
				} else {
					next, err = video.Open(strings.TrimSpace(stream))
				}
				stream, message = "", ""
				if err != nil {
					message = err.Error()
				} else {
					p.Close()
					p = next
				}
				u.RequestRedraw()
			}
			if message != "" {
				u.Label(message)
			}
		}
		video.View(u, p, max(48, u.AvailableHeight()-3*(u.Theme.Height+u.Theme.Gap)))
		video.Controls(u, "transport", p)
	})
	if err != nil {
		log.Print(err)
	}
}
