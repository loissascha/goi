// Command startertext counts words and Unicode code points in a draft.
package main

import (
	"flag"
	"fmt"
	"log"
	"strings"
	"unicode/utf8"

	"github.com/loissascha/goi"
)

func counter() func(*goi.UI) {
	var draft string
	var omitSpaces bool
	return func(u *goi.UI) {
		u.TextArea("draft", "Type or paste a draft here", &draft, 220)
		u.Checkbox("spaces", "Exclude whitespace from character count", &omitSpaces)
		words := strings.Fields(draft)
		text := draft
		if omitSpaces {
			text = strings.Join(words, "")
		}
		u.Label(fmt.Sprintf("Words: %d    Characters: %d", len(words), utf8.RuneCountInString(text)))
	}
}

func main() {
	smoke := flag.Bool("smoke", false, "close after the first frame")
	flag.Parse()
	opts := goi.Options{
		Title: "Text counter", AppID: "io.example.TextCounter",
		Width: 540, Height: 380, OnDemand: true,
	}
	frame := counter()
	err := goi.Run(opts, func(u *goi.UI) {
		frame(u)
		if *smoke {
			u.Close()
		}
	})
	if err != nil {
		log.Fatal(err)
	}
}
