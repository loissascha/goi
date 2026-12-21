// Command video plays an embedded A/V sync test or a supplied path/URL.
package main

import (
	"bufio"
	"bytes"
	_ "embed"
	"errors"
	"flag"
	"fmt"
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

//go:embed english.vtt
var english []byte

//go:embed german.srt
var german []byte

func testClip() (*video.Player, error) {
	p, err := video.OpenReader(bytes.NewReader(clip))
	if err != nil {
		return nil, err
	}
	for _, s := range []video.Subtitle{
		{ID: "en", Language: "en", Label: "English", Data: english},
		{ID: "de", Language: "de", Label: "Deutsch", Data: german},
	} {
		if err := p.AddSubtitle(s); err != nil {
			p.Close()
			return nil, err
		}
	}
	return p, nil
}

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
		return testClip()
	}
	data, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), "video-source.txt"))
	if os.IsNotExist(err) {
		return testClip()
	}
	if err != nil {
		return nil, err
	}
	return video.Open(strings.TrimSpace(string(data)))
}

func main() {
	renderer := flag.String("renderer", "", "graphics API")
	sub := flag.String("subtitle", "", "sidecar SRT or WebVTT path or URL")
	flag.Parse()
	p, err := open()
	if err != nil {
		log.Print(err)
		return
	}
	defer func() { p.Close() }()
	if *sub != "" {
		if err := p.AddSubtitle(video.Subtitle{ID: "external", Label: "External", Source: *sub}); err != nil {
			log.Print(err)
			return
		}
		if err := p.SelectSubtitle("external"); err != nil {
			log.Print(err)
			return
		}
	}
	var stream, message string
	var cinema playerUI
	var background bool
	inline := func(u *goi.UI) {
		if video.BackgroundPlaybackSupported() && u.Checkbox("background", "Continue audio in background", &background) {
			if err := p.SetBackgroundPlayback(background); err != nil {
				log.Print(err)
			}
		}
		if runtime.GOOS == "js" || runtime.GOOS == "windows" || runtime.GOOS == "linux" {
			row := u.Columns(3)
			row[0].TextField("url", "Video or subtitle URL", &stream, goi.TextFieldOptions{Password: true})
			actions := row[1].Columns(2)
			load := actions[0].Button("load", "Open stream")
			add := actions[1].Button("add", "Add subtitles")
			reset := row[2].Button("reset", "Test clip")
			if add {
				id := fmt.Sprintf("Track %d", len(p.Subtitles())+1)
				err := p.AddSubtitle(video.Subtitle{ID: id, Source: strings.TrimSpace(stream)})
				if err == nil {
					err = p.SelectSubtitle(id)
				}
				message, stream = "", ""
				if err != nil {
					message = err.Error()
				}
				u.RequestRedraw()
			}
			if load || reset {
				var next *video.Player
				var err error
				if reset {
					next, err = testClip()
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
		video.OverlayHeight(u, p, max(48, u.AvailableHeight()-20-3*(u.Theme.Height+u.Theme.Gap)), func(o *goi.UI) {
			o.Center(240, func(row *goi.UI) {
				if row.Button("expand", "Expand player") {
					cinema = playerUI{expanded: true, focusPlay: true}
					o.RequestRedraw()
				}
			})
		})
		video.Controls(u, "transport", p)
	}
	theme := goi.Dark()
	theme.Padding = 0
	theme.Background = goi.Color{A: 255}
	err = goi.Run(goi.Options{Title: "Video", Width: 900, Height: 640, Theme: &theme, Renderer: *renderer, OnDemand: true}, func(u *goi.UI) {
		if cinema.expanded {
			video.Overlay(u, p, func(o *goi.UI) { cinema.draw(o, p) })
		} else {
			u.Space(20)
			u.Center(u.AvailableWidth()-40, inline)
		}
	})
	if err != nil {
		log.Print(err)
	}
}
